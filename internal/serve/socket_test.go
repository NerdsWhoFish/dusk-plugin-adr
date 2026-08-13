package serve

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/structpb"

	duskv1alpha1 "github.com/NerdsWhoFish/dusk-plugin-sdk/gen/dusk/v1alpha1"
	sdk "github.com/NerdsWhoFish/dusk-plugin-sdk/plugin"
)

// TestServesOverTheSocket proves the wiring the host actually uses. Everything
// else in this package calls the methods directly and would pass on a plugin
// that cannot be started at all.
func TestServesOverTheSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "adr.sock")

	listener, err := sdk.Listen(socket)
	if err != nil {
		t.Fatalf("binding %s: %v", socket, err)
	}

	server := grpc.NewServer()
	duskv1alpha1.RegisterPluginServiceServer(server, testServer())
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client := duskv1alpha1.NewPluginServiceClient(conn)

	described, err := client.Describe(ctx, &duskv1alpha1.DescribeRequest{})
	if err != nil {
		t.Fatalf("describing over the socket: %v", err)
	}
	if described.GetPluginId() != PluginID {
		t.Errorf("it calls itself %q", described.GetPluginId())
	}

	params, err := structpb.NewStruct(map[string]any{"paths": []any{"0001-one.md", "0002-two.md"}})
	if err != nil {
		t.Fatalf("building parameters: %v", err)
	}

	answered, err := client.Invoke(ctx, &duskv1alpha1.InvokeRequest{Action: ActionNext, Params: params})
	if err != nil {
		t.Fatalf("invoking over the socket: %v", err)
	}
	if !answered.GetOk() {
		t.Fatalf("next_number refused: %s", answered.GetMessage())
	}
	if next := answered.GetDetail().AsMap()["numbers"]; next == nil {
		t.Error("the answer carried no numbers")
	}
}
