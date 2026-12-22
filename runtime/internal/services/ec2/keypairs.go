package ec2

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func decodePublicKeyMaterial(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("PublicKeyMaterial is required")
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", fmt.Errorf("invalid PublicKeyMaterial")
	}
	line := strings.TrimSpace(string(decoded))
	if !strings.HasPrefix(line, "ssh-") {
		return "", fmt.Errorf("PublicKeyMaterial must decode to an OpenSSH public key line")
	}
	return line, nil
}

func sshFingerprint(opensshLine string) string {
	sum := md5.Sum([]byte(opensshLine))
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02x", b)
	}
	return strings.Join(parts, ":")
}

func (h *Handler) importKeyPair(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("KeyName"))
	if name == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter KeyName")
		return
	}
	pubLine, err := decodePublicKeyMaterial(values.Get("PublicKeyMaterial"))
	if err != nil {
		writeEC2Fault(w, "InvalidParameterValue", err.Error())
		return
	}
	keyID, err := newEC2ID("key-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate key pair id")
		return
	}
	kp := state.StoredEC2KeyPair{
		KeyName:          name,
		KeyPairID:        keyID,
		KeyFingerprint:   sshFingerprint(pubLine),
		PublicKeyOpenSSH: pubLine,
		CreatedAt:        nowISO(),
	}
	if err := h.Store.PutEC2KeyPair(ctx, kp); err != nil {
		if errors.Is(err, state.ErrEC2KeyPairExists) {
			writeEC2Fault(w, "InvalidKeyPair.Duplicate", "The keypair already exists")
			return
		}
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2ImportKeyPair(w, keyID, kp.KeyFingerprint, name)
}

func (h *Handler) describeKeyPairs(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	names := memberValues(values, "KeyName")
	filters := parseFilters(values)
	if extra := filterIDs(filters, "key-name"); len(extra) > 0 {
		names = append(names, extra...)
	}
	pairs, err := h.Store.ListEC2KeyPairs(ctx, names)
	if err != nil {
		storeFault(w, err)
		return
	}
	items := make([]queryresp.EC2KeyPairXML, 0, len(pairs))
	for _, kp := range pairs {
		items = append(items, queryresp.EC2KeyPairXML{
			KeyName:        kp.KeyName,
			KeyPairID:      kp.KeyPairID,
			KeyFingerprint: kp.KeyFingerprint,
		})
	}
	queryresp.WriteEC2DescribeKeyPairs(w, items)
}

func (h *Handler) deleteKeyPair(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("KeyName"))
	if name == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter KeyName")
		return
	}
	if err := h.Store.DeleteEC2KeyPair(ctx, name); err != nil {
		if errors.Is(err, state.ErrEC2KeyPairNotFound) {
			writeEC2Fault(w, "InvalidKeyPair.NotFound", "The key pair "+name+" does not exist")
			return
		}
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DeleteKeyPair(w, true)
}

func decodeUserData(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return ""
	}
	return string(decoded)
}