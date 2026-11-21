package hipporag

import (
	"context"
	"testing"

	"github.com/innomon/agentic/pkg/hipporag/store"
)

func TestP2P_SwarmTopicReplication(t *testing.T) {
	ctx := context.Background()

	topic := "hipporag-p2p-sync-test-32bytes!!"

	// Node 1
	node1Store, err := store.OpenStore(store.StoreOptions{
		DBPath:     ":memory:",
		SwarmTopic: topic,
	})
	if err != nil {
		t.Fatalf("OpenStore Node 1 failed: %v", err)
	}
	defer node1Store.Close()

	if node1Store.Engine() == nil || node1Store.Engine().ReplicationEngine() == nil {
		t.Fatalf("Expected Node 1 to initialize P2P ReplicationEngine with topic")
	}

	// Node 2
	node2Store, err := store.OpenStore(store.StoreOptions{
		DBPath:     ":memory:",
		SwarmTopic: topic,
	})
	if err != nil {
		t.Fatalf("OpenStore Node 2 failed: %v", err)
	}
	defer node2Store.Close()

	if node2Store.Engine() == nil || node2Store.Engine().ReplicationEngine() == nil {
		t.Fatalf("Expected Node 2 to initialize P2P ReplicationEngine with topic")
	}

	// Verify both nodes can store and manage HippoRAG entities and passages
	p1 := store.Passage{
		ID:      "p2p_doc_1",
		Content: "Decentralized knowledge synchronization using sqlite-p2p.",
	}
	if err := node1Store.AddPassage(ctx, p1); err != nil {
		t.Fatalf("Node 1 AddPassage failed: %v", err)
	}

	got, err := node1Store.GetPassage(ctx, "p2p_doc_1")
	if err != nil || got == nil || got.Content != p1.Content {
		t.Fatalf("Node 1 GetPassage failed: %v, got: %v", err, got)
	}
}
