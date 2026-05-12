package keys

import "charm.land/bubbles/v2/key"

type WorktreeKeyMap struct {
	Open   key.Binding
	Delete key.Binding
	New    key.Binding
}

var WorktreeKeys = WorktreeKeyMap{
	Open: key.NewBinding(
		key.WithKeys("z"),
		key.WithHelp("z", "open in iTerm2"),
	),
	Delete: key.NewBinding(
		key.WithKeys("Z"),
		key.WithHelp("Z", "delete session"),
	),
	New: key.NewBinding(
		key.WithKeys("n"),
		key.WithHelp("n", "new session"),
	),
}

func WorktreeFullHelp() []key.Binding {
	return []key.Binding{
		WorktreeKeys.Open,
		WorktreeKeys.Delete,
		WorktreeKeys.New,
	}
}
