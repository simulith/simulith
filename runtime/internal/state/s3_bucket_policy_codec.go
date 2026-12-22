package state

import "encoding/json"

func encodePublicAccessBlockJSON(cfg S3PublicAccessBlockConfiguration) (string, error) {
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodePublicAccessBlockJSON(raw string) (S3PublicAccessBlockConfiguration, error) {
	var cfg S3PublicAccessBlockConfiguration
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return S3PublicAccessBlockConfiguration{}, err
	}
	return cfg, nil
}
