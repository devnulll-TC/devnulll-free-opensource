package engine

import "fmt"

// Validate checks structural integrity: supported version, known node types,
// a present start node, and every edge/goto target existing.
func Validate(c *Config) error {
	if c.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (want %d)", c.SchemaVersion, SchemaVersion)
	}
	for i := range c.Bots {
		if err := validateBot(&c.Bots[i]); err != nil {
			return fmt.Errorf("bot %q: %w", c.Bots[i].ID, err)
		}
	}
	return nil
}

func validateBot(b *Bot) error {
	if len(b.Nodes) == 0 {
		return fmt.Errorf("no nodes")
	}
	if b.StartNode == "" {
		return fmt.Errorf("start_node is empty")
	}
	if _, ok := b.Nodes[b.StartNode]; !ok {
		return fmt.Errorf("start_node %q not found", b.StartNode)
	}
	for id, n := range b.Nodes {
		if n.ID != id {
			return fmt.Errorf("node key %q != node.id %q", id, n.ID)
		}
		data, err := n.DecodeData()
		if err != nil {
			return fmt.Errorf("node %q: %w", id, err)
		}
		for outcome, target := range n.Next {
			if _, ok := b.Nodes[target]; !ok {
				return fmt.Errorf("node %q edge %q -> unknown node %q", id, outcome, target)
			}
		}
		if n.Type == NodeGoto {
			if g, ok := data.(*GotoData); ok {
				if _, ok := b.Nodes[g.Target]; !ok {
					return fmt.Errorf("node %q goto -> unknown node %q", id, g.Target)
				}
			}
		}
		if n.Type == NodeSendAlbum {
			if a, ok := data.(*SendAlbumData); ok && (len(a.Items) < 2 || len(a.Items) > 10) {
				return fmt.Errorf("node %q: album must have 2-10 items, got %d", id, len(a.Items))
			}
		}
	}
	return nil
}
