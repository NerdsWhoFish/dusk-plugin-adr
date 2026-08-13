// Package serve implements PluginService over the socket the host provides.
package serve

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/github"
)

// PluginID names this plugin to the host and scopes its observations.
const PluginID = "adr"

// SchemaVersion is the contract this plugin was compiled against.
const SchemaVersion = "v1alpha1"

// Repository is what this plugin needs from where the records live. An
// interface so a fixture can stand in, not so a second backend can.
type Repository interface {
	Repo(ctx context.Context) (*github.Repo, error)
	Head(ctx context.Context, branch string) (string, error)
	Files(ctx context.Context, ref, directory, suffix string) (github.Tree, error)
	File(ctx context.Context, filePath, ref string) ([]byte, string, error)
	CreateBranch(ctx context.Context, name, from string) error
	Write(ctx context.Context, commit github.Commit) error
	Propose(ctx context.Context, proposal github.Proposal) (*github.PullRequest, error)
	OpenFor(ctx context.Context, branch string) (*github.PullRequest, error)
	Link(filePath, ref string) string
}

// Connect opens a repository from a configuration. Injectable so tests need no
// network and no credential.
type Connect func(settings Settings) Repository

// Server implements duskv1alpha1.PluginServiceServer.
type Server struct {
	duskv1alpha1.UnimplementedPluginServiceServer

	Version string
	Connect Connect

	// Now is read rather than called directly so a test can pin the date a
	// record is stamped with.
	Now func() time.Time

	// held is the last parse of each configured directory, so an unchanged
	// repository costs one call rather than a download.
	mu   sync.Mutex
	held map[string]*view
}

// view is one parsed reading of a directory at a commit.
type view struct {
	log    *adr.Log
	sha    string
	branch string
}

func (s *Server) connect() Connect {
	if s.Connect != nil {
		return s.Connect
	}
	return func(settings Settings) Repository {
		return &github.Client{Repository: settings.Repository, Token: settings.Token}
	}
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

// Describe declares what this plugin emits, what it needs, and what can be done
// to a decision.
func (s *Server) Describe(context.Context, *duskv1alpha1.DescribeRequest) (*duskv1alpha1.DescribeResponse, error) {
	return &duskv1alpha1.DescribeResponse{
		PluginId:      PluginID,
		Version:       s.Version,
		SchemaVersion: SchemaVersion,
		EmitsKinds:    []string{adr.KindRecord, adr.KindLog},
		ConfigFields:  configFields(),
		Actions:       actions(),
		Ui:            views(),

		// GitHub meters per account rather than per repository, so this key is
		// coarser than the real limit. It is the closest a field name gets.
		Budget: &duskv1alpha1.SourceBudget{KeyFields: []string{"repository"}},
	}, nil
}

func views() []*duskv1alpha1.UIContribution {
	return []*duskv1alpha1.UIContribution{
		{
			// Declared rather than drawn: a decision is a handful of fields, so
			// this ships no JavaScript and needs no decision about trusting any.
			Title:          "This decision",
			AppliesToKinds: []string{adr.KindRecord},
			Spec: &duskv1alpha1.ViewSpec{
				Layout: duskv1alpha1.ViewLayout_VIEW_LAYOUT_BADGES,
				Empty:  "Nothing is recorded about this decision.",
				Fields: []*duskv1alpha1.ViewField{
					{Source: "number", Label: "Number", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_CODE},
					{Source: "state", Label: "State", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_BADGE},
					{Source: "date", Label: "Decided"},
					{Source: "supersedes", Label: "Supersedes"},
					{Source: "superseded_by", Label: "Superseded by"},
					{Source: "amends", Label: "Amends"},
					{Source: "amendments", Label: "Amendments"},
					{Source: "conforms", Label: "Conforms", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_BADGE},
					{Source: "path", Label: "File", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_CODE},
				},
			},
		},
		{
			Title:          "This decision log",
			AppliesToKinds: []string{adr.KindLog},
			Spec: &duskv1alpha1.ViewSpec{
				Layout: duskv1alpha1.ViewLayout_VIEW_LAYOUT_BADGES,
				Empty:  "No decisions have been recorded here.",
				Fields: []*duskv1alpha1.ViewField{
					{Source: "records", Label: "Records"},
					{Source: "highest", Label: "Highest", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_CODE},
					{Source: "next", Label: "Next", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_CODE},
					{Source: "gaps", Label: "Gaps"},
					{Source: "index_matches", Label: "Index matches", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_BADGE},
					{Source: "problems", Label: "Problems"},
					{Source: "index_path", Label: "Index", Format: duskv1alpha1.ViewFormat_VIEW_FORMAT_CODE},
				},
			},
		},
	}
}

func configFields() []*duskv1alpha1.ConfigField {
	return []*duskv1alpha1.ConfigField{
		{
			Name:     "repository",
			Label:    "Repository",
			Help:     "Which repository holds the decisions, as owner/name",
			Type:     duskv1alpha1.ConfigFieldType_CONFIG_FIELD_TYPE_STRING,
			Required: true,
			Pattern:  `^[^/\s]+/[^/\s]+$`,
		},
		{
			Name:      "token",
			Label:     "GitHub token",
			Help:      "Contents read and write, and pull requests write. Entered here and never read back.",
			Type:      duskv1alpha1.ConfigFieldType_CONFIG_FIELD_TYPE_STRING,
			Required:  true,
			Sensitive: true,
		},
		{
			Name:         "directory",
			Label:        "Directory",
			Help:         "Where the records live in that repository.",
			Type:         duskv1alpha1.ConfigFieldType_CONFIG_FIELD_TYPE_STRING,
			DefaultValue: DefaultDirectory,
		},
		{
			Name:         "index",
			Label:        "Index file",
			Help:         "The file inside that directory whose table lists the records.",
			Type:         duskv1alpha1.ConfigFieldType_CONFIG_FIELD_TYPE_STRING,
			DefaultValue: DefaultIndex,
		},
		{
			Name:  "branch",
			Label: "Branch",
			Help:  "What to read, and what a proposal is opened against. Defaults to the repository's own default.",
			Type:  duskv1alpha1.ConfigFieldType_CONFIG_FIELD_TYPE_STRING,
		},
		{
			Name:  "namespace",
			Label: "Namespace",
			Help:  "What refs are namespaced by. Defaults to the repository name.",
			Type:  duskv1alpha1.ConfigFieldType_CONFIG_FIELD_TYPE_STRING,
		},
	}
}

// GetAsset serves nothing. Every view this plugin contributes is declared, so
// there is no JavaScript to fetch and no trust decision to make.
func (s *Server) GetAsset(request *duskv1alpha1.GetAssetRequest, _ duskv1alpha1.PluginService_GetAssetServer) error {
	return status.Errorf(codes.NotFound, "this plugin declares its views and publishes no asset, so %q does not exist", request.GetName())
}

// ValidateConfig proves the token reaches the directory, so a bad one fails
// where it was entered rather than as a silent ingest failure hours later.
func (s *Server) ValidateConfig(ctx context.Context, request *duskv1alpha1.ValidateConfigRequest) (*duskv1alpha1.ValidateConfigResponse, error) {
	settings, fieldErrors := readConfig(request.GetConfig())
	if len(fieldErrors) > 0 {
		return &duskv1alpha1.ValidateConfigResponse{
			Ok: false, Message: "that configuration is incomplete", FieldErrors: fieldErrors,
		}, nil
	}

	seen, err := s.load(ctx, settings, "")
	if err != nil {
		return &duskv1alpha1.ValidateConfigResponse{Ok: false, Message: err.Error()}, nil
	}
	if len(seen.log.Records) == 0 {
		return &duskv1alpha1.ValidateConfigResponse{
			Ok:      true,
			Message: fmt.Sprintf("reached %s, and %s holds no records yet", settings.Repository, settings.Directory),
		}, nil
	}

	return &duskv1alpha1.ValidateConfigResponse{
		Ok: true,
		Message: fmt.Sprintf("reached %s and read %d records from %s",
			settings.Repository, len(seen.log.Records), settings.Directory),
	}, nil
}

// Ingest sends one complete batch and closes, so a call is one whole view the
// host can replace the last one with.
func (s *Server) Ingest(request *duskv1alpha1.IngestRequest, stream duskv1alpha1.PluginService_IngestServer) error {
	settings, fieldErrors := readConfig(request.GetConfig())
	if len(fieldErrors) > 0 {
		return status.Errorf(codes.InvalidArgument, "incomplete configuration: %v", fieldErrors)
	}

	seen, err := s.load(stream.Context(), settings, "")
	if err != nil {
		return status.Error(codes.Unavailable, err.Error())
	}

	batch := seen.log.Batch(s.origin(settings, seen.sha))
	return stream.Send(&duskv1alpha1.IngestResponse{Batch: batch})
}

func (s *Server) origin(settings Settings, version string) adr.Origin {
	client := s.connect()(settings)
	return adr.Origin{
		Source:     PluginID,
		Namespace:  settings.Namespace,
		Version:    version,
		ObservedAt: s.now(),
		Link:       func(filePath string) string { return client.Link(filePath, version) },
	}
}

// load reads a directory at a ref, reusing the last parse when the commit has
// not moved. An unchanged repository therefore costs one call.
func (s *Server) load(ctx context.Context, settings Settings, ref string) (*view, error) {
	client := s.connect()(settings)

	if ref == "" {
		branch, err := s.branchOf(ctx, client, settings)
		if err != nil {
			return nil, err
		}
		ref = branch
	}

	sha, err := client.Head(ctx, ref)
	if err != nil {
		return nil, err
	}

	key := settings.key() + "@" + ref
	s.mu.Lock()
	held, ok := s.held[key]
	s.mu.Unlock()

	if ok && held.sha == sha {
		return held, nil
	}

	files, err := client.Files(ctx, sha, settings.Directory, ".md")
	if err != nil {
		return nil, err
	}

	log, err := build(settings, files)
	if err != nil {
		return nil, err
	}
	seen := &view{log: log, sha: sha, branch: ref}

	s.mu.Lock()
	if s.held == nil {
		s.held = map[string]*view{}
	}
	s.held[key] = seen
	s.mu.Unlock()

	return seen, nil
}

// build turns the files of a directory into a log. A file that does not parse
// is an error rather than a record quietly missing from the catalog.
func build(settings Settings, files github.Tree) (*adr.Log, error) {
	var records []*adr.Record
	index := adr.ParseIndex(settings.IndexPath(), nil)

	for filePath, content := range files {
		switch {
		case filePath == settings.IndexPath():
			index = adr.ParseIndex(filePath, content)
		case adr.IsRecord(filePath):
			record, err := adr.Parse(filePath, content)
			if err != nil {
				return nil, err
			}
			records = append(records, record)
		}
	}
	return adr.NewLog(settings.Directory, records, index), nil
}

// DefaultDirectory and DefaultIndex are the layout this was built against, and
// the one MADR itself suggests.
const (
	DefaultDirectory = "adr"
	DefaultIndex     = "README.md"
)

// Settings is this plugin's configuration, read from what Describe declared.
type Settings struct {
	Repository github.Repository
	Token      string
	Directory  string
	Index      string
	Branch     string
	Namespace  string
}

// IndexPath is where the index lives in the repository.
func (s Settings) IndexPath() string { return s.Directory + "/" + s.Index }

func (s Settings) key() string { return s.Repository.String() + "/" + s.Directory }

func (s *Server) branchOf(ctx context.Context, client Repository, settings Settings) (string, error) {
	if settings.Branch != "" {
		return settings.Branch, nil
	}

	repo, err := client.Repo(ctx)
	if err != nil {
		return "", err
	}
	if repo.DefaultBranch == "" {
		return "", fmt.Errorf("%s reports no default branch", settings.Repository)
	}
	return repo.DefaultBranch, nil
}

func readConfig(config *structpb.Struct) (Settings, map[string]string) {
	fields := config.GetFields()
	read := func(name string) string { return strings.TrimSpace(fields[name].GetStringValue()) }

	settings := Settings{
		Token:     read("token"),
		Directory: strings.Trim(read("directory"), "/"),
		Index:     strings.Trim(read("index"), "/"),
		Branch:    read("branch"),
		Namespace: read("namespace"),
	}
	if settings.Directory == "" {
		settings.Directory = DefaultDirectory
	}
	if settings.Index == "" {
		settings.Index = DefaultIndex
	}

	problems := map[string]string{}
	repository, err := github.ParseRepository(read("repository"))
	if err != nil {
		problems["repository"] = "which repository holds the decisions? Give it as owner/name"
	}
	settings.Repository = repository

	if settings.Token == "" {
		problems["token"] = "a token is needed to read the repository and to open a proposal"
	}
	if settings.Namespace == "" {
		settings.Namespace = strings.ToLower(repository.Name)
	}

	if len(problems) == 0 {
		return settings, nil
	}
	return settings, problems
}
