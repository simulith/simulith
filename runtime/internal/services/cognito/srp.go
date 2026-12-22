package cognito

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const (
	srpNHex = "FFFFFFFFFFFFFFFFC90FDAA22168C234C4C6628B80DC1CD1" +
		"29024E088A67CC74020BBEA63B139B22514A08798E3404DD" +
		"EF9519B3CD3A431B302B0A6DF25F14374FE1356D6D51C245" +
		"E485B576625E7EC6F44C42E9A637ED6B0BFF5CB6F406B7ED" +
		"EE386BFB5A899FA5AE9F24117C4B1FE649286651ECE45B3D" +
		"C2007CB8A163BF0598DA48361C55D39A69163FA8FD24CF5F" +
		"83655D23DCA3AD961C62F356208552BB9ED529077096966D" +
		"670C354E4ABC9804F1746C08CA18217C32905E462E36CE3B" +
		"E39E772C180E86039B2783A2EC07A28FB5C55DF06F4C52C9" +
		"DE2BCBF6955817183995497CEA956AE515D2261898FA0510" +
		"15728E5A8AAAC42DAD33170D04507A33A85521ABDF1CBA64" +
		"ECFB850458DBEF0A8AEA71575D060C7DB3970F85A6E1E4C7" +
		"ABF5AE8CDB0933D71E8C94E04A25619DCEE3D2261AD2EE6B" +
		"F12FFA06D98A0864D87602733EC86A64521F2B18177B200C" +
		"BBE117577A615D6C770988C0BAD946E208E24FA074E5AB31" +
		"43DB5BFCE0FD108E4B82D120A93AD2CAFFFFFFFFFFFFFFFF"
	srpGHex      = "2"
	srpInfoBits  = "Caldera Derived Key"
	srpSaltBytes = 16
)

type srpChallenge struct {
	SRPB        string
	Salt        string
	SecretBlock string
}

type srpSession struct {
	UserPoolID   string
	ClientID     string
	Username     string
	UserIDForSRP string
	PoolName     string
	SRPA         string
	SRPB         string
	Salt         string
	SecretBlock  string
	SmallB       *big.Int
}

func poolNameFromID(poolID string) (string, error) {
	parts := strings.Split(poolID, "_")
	if len(parts) != 2 || parts[1] == "" {
		return "", fmt.Errorf("invalid user pool id")
	}
	return parts[1], nil
}

func newSRPChallenge(poolName, userIDForSRP, password, srpAHex string) (*srpChallenge, *srpSession, error) {
	bigN := hexToBigInt(srpNHex)
	g := hexToBigInt(srpGHex)
	k := hexToBigInt(hexHash("00" + srpNHex + "0" + srpGHex))

	saltBytes := make([]byte, srpSaltBytes)
	if _, err := rand.Read(saltBytes); err != nil {
		return nil, nil, err
	}
	saltHex := hex.EncodeToString(saltBytes)

	userPass := fmt.Sprintf("%s%s:%s", poolName, userIDForSRP, password)
	userPassHash := hashSha256Hex([]byte(userPass))
	xVal := hexToBigInt(hexHash(padHex(hexToBigInt(saltHex).Text(16)) + userPassHash))
	vVal := new(big.Int).Exp(g, xVal, bigN)

	smallB := randomBigInt(128)
	bigB := new(big.Int).Mod(
		new(big.Int).Add(
			new(big.Int).Mul(k, vVal),
			new(big.Int).Exp(g, smallB, bigN),
		),
		bigN,
	)
	if bigB.Sign() == 0 {
		return newSRPChallenge(poolName, userIDForSRP, password, srpAHex)
	}

	secretBlockBytes := make([]byte, 32)
	if _, err := rand.Read(secretBlockBytes); err != nil {
		return nil, nil, err
	}
	secretBlock := base64.StdEncoding.EncodeToString(secretBlockBytes)

	challenge := &srpChallenge{
		SRPB:        bigToHex(bigB),
		Salt:        saltHex,
		SecretBlock: secretBlock,
	}
	session := &srpSession{
		UserIDForSRP: userIDForSRP,
		PoolName:     poolName,
		SRPA:         srpAHex,
		SRPB:         challenge.SRPB,
		Salt:         challenge.Salt,
		SecretBlock:  challenge.SecretBlock,
		SmallB:       smallB,
	}
	return challenge, session, nil
}

func verifySRPPasswordClaim(session *srpSession, password, timestamp, signatureB64 string) bool {
	if session == nil || password == "" || timestamp == "" || signatureB64 == "" {
		return false
	}
	bigN := hexToBigInt(srpNHex)
	g := hexToBigInt(srpGHex)

	bigA := hexToBigInt(session.SRPA)
	bigB := hexToBigInt(session.SRPB)

	userPass := fmt.Sprintf("%s%s:%s", session.PoolName, session.UserIDForSRP, password)
	userPassHash := hashSha256Hex([]byte(userPass))
	xVal := hexToBigInt(hexHash(padHex(hexToBigInt(session.Salt).Text(16)) + userPassHash))
	vVal := new(big.Int).Exp(g, xVal, bigN)
	uVal := calculateU(bigA, bigB)

	// Server-side SRP shared secret: S = (A * v^u)^b mod N
	intVal := new(big.Int).Exp(vVal, uVal, bigN)
	intVal.Mul(bigA, intVal)
	intVal.Exp(intVal, session.SmallB, bigN)
	sVal := new(big.Int).Mod(intVal, bigN)

	hkdf := computeHKDF(padHex(bigToHex(sVal)), padHex(bigToHex(uVal)))

	secretBlockBytes, err := base64.StdEncoding.DecodeString(session.SecretBlock)
	if err != nil {
		return false
	}
	msg := session.PoolName + session.UserIDForSRP + string(secretBlockBytes) + timestamp
	mac := hmac.New(sha256.New, hkdf)
	mac.Write([]byte(msg))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureB64))
}

func parseSRPTimestamp(ts string) (time.Time, error) {
	ts = strings.TrimSpace(ts)
	// amazon-cognito-identity-js DateHelper: "Wed Sep 9 15:04:05 UTC 2026" (24h, unpadded day).
	if before, after, ok := strings.Cut(ts, " UTC "); ok && after != "" {
		combined := before + " " + after
		for _, layout := range []string{"Mon Jan 2 15:04:05 2006", "Mon Jan 2 03:04:05 2006"} {
			if t, err := time.ParseInLocation(layout, combined, time.UTC); err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("unsupported UTC timestamp: %q", ts)
	}
	for _, layout := range []string{"Mon Jan 2 15:04:05 MST 2006", "Mon Jan 2 03:04:05 MST 2006"} {
		if t, err := time.Parse(layout, ts); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported timestamp: %q", ts)
}

func hashSha256Hex(buf []byte) string {
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}

func hexHash(hexStr string) string {
	buf, err := hex.DecodeString(hexStr)
	if err != nil {
		return ""
	}
	return hashSha256Hex(buf)
}

func hexToBigInt(hexStr string) *big.Int {
	i, ok := new(big.Int).SetString(hexStr, 16)
	if !ok {
		panic(fmt.Sprintf("invalid hex big int: %q", hexStr))
	}
	return i
}

func bigToHex(val *big.Int) string {
	return val.Text(16)
}

func randomBigInt(n int) *big.Int {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hexToBigInt(hex.EncodeToString(b))
}

func padHex(hexStr string) string {
	if len(hexStr)%2 == 1 {
		hexStr = "0" + hexStr
	} else if strings.ContainsAny(string(hexStr[0]), "89ABCDEFabcdef") {
		hexStr = "00" + hexStr
	}
	return hexStr
}

func computeHKDF(ikm, salt string) []byte {
	ikmb, _ := hex.DecodeString(ikm)
	saltb, _ := hex.DecodeString(salt)

	extractor := hmac.New(sha256.New, saltb)
	extractor.Write(ikmb)
	prk := extractor.Sum(nil)
	infoBitsUpdate := append([]byte(srpInfoBits), byte(1))
	extractor = hmac.New(sha256.New, prk)
	extractor.Write(infoBitsUpdate)
	return extractor.Sum(nil)[:16]
}

func calculateU(bigA, bigB *big.Int) *big.Int {
	return hexToBigInt(hexHash(padHex(bigA.Text(16)) + padHex(bigB.Text(16))))
}
