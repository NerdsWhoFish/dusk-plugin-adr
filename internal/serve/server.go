// Package serve implements PluginService over the socket the host provides.
package serve

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/NerdsWhoFish/dusk-plugin-sdk/conformance"
	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"

	"github.com/NerdsWhoFish/dusk-plugin-adr/pkg/adr"
)

// PluginID names this plugin to the host.
const PluginID = "adr"

// SchemaVersion is the contract this plugin was compiled against.
const SchemaVersion = "v1alpha1"

// Server implements duskv1alpha1.PluginServiceServer.
type Server struct {
	duskv1alpha1.UnimplementedPluginServiceServer

	Version string

	// Now is read rather than called directly so a test can pin the date a
	// record is stamped with.
	Now func() time.Time
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Server) today() string { return s.now().Format("2006-01-02") }

// Describe declares what this plugin can do. It emits no kinds and takes no
// configuration, because it reaches nothing: every action is a function over
// text the caller passes in.
func (s *Server) Describe(context.Context, *duskv1alpha1.DescribeRequest) (*duskv1alpha1.DescribeResponse, error) {
	return &duskv1alpha1.DescribeResponse{
		PluginId:      PluginID,
		Version:       s.Version,
		SchemaVersion: SchemaVersion,
		Actions:       actions(),
	}, nil
}

// ValidateConfig always agrees. There is nothing to configure and therefore
// nothing that can be misconfigured.
func (s *Server) ValidateConfig(context.Context, *duskv1alpha1.ValidateConfigRequest) (*duskv1alpha1.ValidateConfigResponse, error) {
	return &duskv1alpha1.ValidateConfigResponse{
		Ok:      true,
		Message: "this plugin reaches nothing, so there is nothing to configure",
	}, nil
}

// Ingest returns an empty batch rather than an error. This plugin observes
// nothing, and failing a scheduled run would mark a source unhealthy for it.
func (s *Server) Ingest(_ *duskv1alpha1.IngestRequest, stream duskv1alpha1.PluginService_IngestServer) error {
	return stream.Send(&duskv1alpha1.IngestResponse{
		Batch: &duskv1alpha1.IngestBatch{SchemaVersion: conformance.SchemaVersion},
	})
}

// GetAsset serves nothing. This plugin contributes no view, because the entity
// pages it is about are declared by whoever calls it (ADR-0004).
func (s *Server) GetAsset(request *duskv1alpha1.GetAssetRequest, _ duskv1alpha1.PluginService_GetAssetServer) error {
	return status.Errorf(codes.NotFound, "this plugin publishes no asset, so %q does not exist", request.GetName())
}

// Status has nothing to poll. Every action finishes inside one call, because
// every action is a pure function.
func (s *Server) Status(context.Context, *duskv1alpha1.StatusRequest) (*duskv1alpha1.StatusResponse, error) {
	return nil, status.Error(codes.Unimplemented,
		"this plugin runs nothing asynchronously, so there is no handle to poll")
}

// Kinds are the entity kinds a caller declares from what this plugin returns.
// They are not emitted here, which is what keeps drift silent about them.
var Kinds = []string{adr.KindRecord, adr.KindLog}
