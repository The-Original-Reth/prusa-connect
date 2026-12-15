package natsbind

// This file has what a node for this machine alone adds: Config.LocalOnly
// makes it listen on the loopback address on ports the system chooses, so the
// addresses a node below needs are known only once it listens.

// JoinAddress returns the address a node on this machine sends its join
// request to: the client listener of this node's NATS server. It is empty
// before Start, because a listener may take a port the system chooses.
func (b *Binding) JoinAddress() string {
	b.mu.Lock()
	srv := b.srv
	b.mu.Unlock()
	if srv == nil {
		return ""
	}
	return listenerOf(srv, protocolClient)
}

// leafRemoteForChildren returns the leafnode address a grant carries: the
// advertised one, or on a node for this machine alone the address its
// leafnode listener got.
func (b *Binding) leafRemoteForChildren() string {
	if !b.cfg.LocalOnly {
		return b.cfg.AdvertisedLeafRemote
	}
	b.mu.Lock()
	srv := b.srv
	b.mu.Unlock()
	if srv == nil {
		return ""
	}
	return "nats://" + listenerOf(srv, protocolLeaf)
}
