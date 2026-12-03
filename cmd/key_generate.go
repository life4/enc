package cmd

import (
	"bytes"
	stdcrypto "crypto"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/ProtonMail/gopenpgp/v2/crypto"
	"github.com/spf13/cobra"
)

type KeyGenerate struct {
	cfg     Config
	name    string
	email   string
	ktype   string
	hash    string
	comment string
	bits    int
	ttl     string
}

const (
	day  = 24 * time.Hour
	year = 8766 * time.Hour // average year is 365.25 days
)

func (cmd KeyGenerate) Command() *cobra.Command {
	c := &cobra.Command{
		Use:     "generate",
		Aliases: []string{"create", "g"},
		Args:    cobra.NoArgs,
		Short:   "Generate new private key",
		Example: "enc key generate > private.key",
		RunE: func(_ *cobra.Command, args []string) error {
			return cmd.run()
		},
	}
	c.Flags().StringVarP(&cmd.name, "name", "n", "", "your full name")
	c.Flags().StringVarP(&cmd.email, "email", "e", "", "your email address")
	c.Flags().StringVarP(&cmd.comment, "comment", "c", "", "a note to add to the key")
	// ML-DSA-87 is fast and claimed by NSA to have level 5 security level.
	// https://www.ietf.org/archive/id/draft-prabel-pquip-pqc-guidance-00.html
	c.Flags().StringVarP(&cmd.ktype, "type", "t", "ML-DSA-87", "asymmetric encryption algorithm to use")
	c.Flags().IntVarP(&cmd.bits, "bits", "b", 4096, "size of RSA key in bits")
	c.Flags().StringVarP(&cmd.hash, "hash", "", "SHA-256", "hash algorithm to use")
	c.Flags().StringVar(
		&cmd.ttl, "ttl", "1y",
		"validity period of the key. Can be a date (2020-12-30) or duration (4y30d, 24h)",
	)
	return c
}

func (cmd KeyGenerate) run() error {
	username := cmd.Username()
	email := cmd.Email()
	ttl, err := ParseDuration(cmd.ttl)
	if err != nil {
		return fmt.Errorf("cannot parse --ttl: %v", err)
	}

	alg := cmd.algorithm()
	if alg == 0 {
		return fmt.Errorf("unsupported --type: %v", cmd.ktype)
	}
	if alg != packet.PubKeyAlgoRSA && cmd.bits != 4096 {
		return errors.New("--bits has effect only with 'rsa' key type")
	}
	if alg < 30 {
		fmt.Fprintln(os.Stderr, "⚠️  WARNING: key --type is not quantum-proof; use ML-DSA or SLH-DSA instead")
	}
	hashAlg := cmd.hashAlgorithm()
	if hashAlg == 0 {
		return fmt.Errorf("unsupported --hash: %v", cmd.hash)
	}
	cfg := &packet.Config{
		Algorithm:              alg,
		RSABits:                cmd.bits,
		KeyLifetimeSecs:        uint32(ttl.Seconds()),
		Time:                   crypto.GetTime,
		DefaultHash:            hashAlg,
		DefaultCipher:          packet.CipherAES256,
		DefaultCompressionAlgo: packet.CompressionZLIB,
		V6Keys:                 true,
	}

	entity, err := openpgp.NewEntity(username, cmd.comment, email, cfg)
	if err != nil {
		return fmt.Errorf("cannot create entity: %v", err)
	}
	if entity.PrivateKey == nil {
		return errors.New("cannot generate private key")
	}
	err = entity.SerializePrivateWithoutSigning(cmd.cfg, nil)
	if err != nil {
		return fmt.Errorf("cannot serialize key: %v", err)
	}
	return nil
}

func (cmd KeyGenerate) Username() string {
	if cmd.name != "" {
		return cmd.name
	}
	user, err := user.Current()
	if err == nil {
		if user.Name != "" {
			return user.Name
		}
		return user.Username
	}
	return ""
}

func (cmd KeyGenerate) Email() string {
	if cmd.email != "" {
		return cmd.email
	}
	c := exec.Command("git", "config", "user.email")
	var stdout bytes.Buffer
	c.Stdout = &stdout
	err := c.Run()
	if err == nil {
		return strings.TrimSpace(stdout.String())
	}
	return ""
}

func (cmd KeyGenerate) algorithm() packet.PublicKeyAlgorithm {
	slug := strings.ToLower(cmd.ktype)
	slug = strings.ReplaceAll(slug, "-", "")
	slug = strings.ReplaceAll(slug, "_", "")
	switch slug {
	case "rsa":
		return packet.PubKeyAlgoRSA
	case "x25519", "eddsa":
		return packet.PubKeyAlgoEdDSA
	case "elgamal":
		return packet.PubKeyAlgoElGamal
	case "dsa":
		return packet.PubKeyAlgoDSA
	case "ecdh":
		return packet.PubKeyAlgoECDH
	case "ecdsa":
		return packet.PubKeyAlgoECDSA
	case "mldsa65ed25519", "mldsa65":
		return packet.PubKeyAlgoMldsa65Ed25519
	case "mldsa87ed448", "mldsa", "mldsa87":
		return packet.PubKeyAlgoMldsa87Ed448
	case "slhdsashake128s":
		return packet.PubKeyAlgoSlhdsaShake128s
	case "slhdsashake128f":
		return packet.PubKeyAlgoSlhdsaShake128f
	case "slhdsashake256s", "slhdsa":
		return packet.PubKeyAlgoSlhdsaShake256s
	default:
		return 0
	}
}

func (cmd KeyGenerate) hashAlgorithm() stdcrypto.Hash {
	slug := strings.ToLower(cmd.hash)
	slug = strings.ReplaceAll(slug, "-", "")
	slug = strings.ReplaceAll(slug, "_", "")
	switch slug {
	case "sha256":
		return stdcrypto.SHA256
	case "sha384":
		return stdcrypto.SHA384
	case "sha512":
		return stdcrypto.SHA512
	case "sha3224":
		return stdcrypto.SHA3_224
	case "sha3256", "sha3":
		return stdcrypto.SHA3_256
	case "sha3384":
		return stdcrypto.SHA3_384
	case "sha3512":
		return stdcrypto.SHA3_512
	case "sha512256":
		return stdcrypto.SHA512_256
	case "blake2s256":
		return stdcrypto.BLAKE2s_256
	case "blake2b256":
		return stdcrypto.BLAKE2b_256
	case "blake2b384":
		return stdcrypto.BLAKE2b_384
	case "blake2b512":
		return stdcrypto.BLAKE2b_512
	default:
		return 0
	}
}

func ParseDuration(ttl string) (time.Duration, error) {
	if ttl == "" {
		return 0, nil
	}
	t, err := time.Parse(time.DateOnly, ttl)
	if err == nil {
		return time.Until(t), nil
	}

	var shift time.Duration

	// parse years
	parts := strings.Split(ttl, "y")
	if len(parts) == 2 {
		years, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, fmt.Errorf("parse year: %v", err)
		}
		shift += time.Duration(years) * year
		ttl = parts[1]
	}

	// parse days
	parts = strings.Split(ttl, "d")
	if len(parts) == 2 {
		days, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, fmt.Errorf("parse year: %v", err)
		}
		shift += time.Duration(days) * day
		ttl = parts[1]
	}

	if ttl == "" {
		return shift, nil
	}
	d, err := time.ParseDuration(ttl)
	if err != nil {
		return 0, err
	}
	return d + shift, nil
}
