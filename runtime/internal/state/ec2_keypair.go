package state

import "errors"

// StoredEC2KeyPair is an imported SSH public key (ImportKeyPair).
type StoredEC2KeyPair struct {
	KeyName          string
	KeyPairID        string
	KeyFingerprint   string
	PublicKeyOpenSSH string
	CreatedAt        string
}

// ErrEC2KeyPairNotFound is returned when a key pair name is missing.
var ErrEC2KeyPairNotFound = errors.New("ec2 key pair not found")

// ErrEC2KeyPairExists is returned on duplicate ImportKeyPair.
var ErrEC2KeyPairExists = errors.New("ec2 key pair already exists")