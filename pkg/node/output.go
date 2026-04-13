package node

// NodeOutput collects packets to be sent to named output ports.
// It supports method chaining for multi-port routing:
//
//	return NodeOutput{}.Send("urgent", urgentPacket).Send("normal", normalPacket)
type NodeOutput struct {
	packets map[string]Packet
}

// Send routes a packet to the named output port. Returns the NodeOutput
// for chaining.
func (o NodeOutput) Send(portName string, packet Packet) NodeOutput {
	if o.packets == nil {
		o.packets = make(map[string]Packet)
	}
	o.packets[portName] = packet
	return o
}

// SendMap routes a raw map to the named output port. Convenience wrapper
// around Send that creates a Packet from the map.
func (o NodeOutput) SendMap(portName string, data map[string]any) NodeOutput {
	return o.Send(portName, NewPacket(data))
}

// Packets returns all output port→packet mappings.
func (o NodeOutput) Packets() map[string]Packet {
	if o.packets == nil {
		return map[string]Packet{}
	}
	return o.packets
}

// HasPort returns true if a packet was sent to the named port.
func (o NodeOutput) HasPort(portName string) bool {
	if o.packets == nil {
		return false
	}
	_, ok := o.packets[portName]
	return ok
}

// Packet returns the packet sent to the named port, or nil.
func (o NodeOutput) Packet(portName string) Packet {
	if o.packets == nil {
		return nil
	}
	return o.packets[portName]
}

// IsEmpty returns true if no packets were sent.
func (o NodeOutput) IsEmpty() bool {
	return len(o.packets) == 0
}
