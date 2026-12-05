package models

type Tunnel struct {
	LocalPort       int
	DestinationHost string
	DestinationPort int
}

type Server struct {
	ID       int64
	Name     string
	Host     string
	Port     int
	Username string
	Tunnel   *Tunnel
}
