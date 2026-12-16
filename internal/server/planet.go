package server

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type planetRoot struct {
	Identity  string   `json:"identity"`
	Endpoints []string `json:"endpoints"`
}

type planetWorld struct {
	Official  bool         `json:"official"`
	ID        string       `json:"id"`
	Timestamp uint64       `json:"timestamp"`
	Roots     []planetRoot `json:"roots"`
	signer    []byte
}

const worldHeader = 1 + 8 + 8 + 64
const worldSignature = 96
const maxWorldSize = 4096 // Four roots, each with at most 32 IPv6 sockets.

func publicRootIdentity(identity string) ([]byte, error) {
	parts := strings.Split(identity, ":")
	if len(parts) != 3 || len(parts[0]) != 10 || parts[1] != "0" || len(parts[2]) != 128 {
		return nil, errors.New("invalid public root identity")
	}
	id, err := hex.DecodeString(parts[0])
	if err != nil || id[0] == 255 || [5]byte(id) == [5]byte{} {
		return nil, errors.New("invalid root node address")
	}
	pub, err := hex.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid root public key")
	}
	// Identity::serialize emits a zero type and a zero private key length.
	return append(append(append(id, 0), pub...), 0), nil
}

func worldRoots(roots []planetRoot) ([]byte, error) {
	if len(roots) < 1 || len(roots) > 4 {
		return nil, errors.New("a Planet requires one to four roots")
	}
	buf := bytes.NewBuffer([]byte{byte(len(roots))})
	seen := make(map[[5]byte]bool)
	for _, root := range roots {
		identity, err := publicRootIdentity(root.Identity)
		if err != nil {
			return nil, err
		}
		id := [5]byte(identity)
		if seen[id] {
			return nil, errors.New("duplicate root node address")
		}
		seen[id] = true
		buf.Write(identity)
		if len(root.Endpoints) < 1 || len(root.Endpoints) > 32 {
			return nil, errors.New("each root requires 1 to 32 endpoints")
		}
		buf.WriteByte(byte(len(root.Endpoints)))
		for _, ep := range root.Endpoints {
			ipText, portText, ok := strings.Cut(ep, "/")
			ip, err := netip.ParseAddr(ipText)
			port, pErr := strconv.ParseUint(portText, 10, 16)
			if !ok || err != nil || pErr != nil || port == 0 || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
				return nil, fmt.Errorf("invalid root endpoint %q", ep)
			}
			ip = ip.Unmap()
			if ip.Is4() {
				buf.WriteByte(4)
			} else {
				buf.WriteByte(6)
			}
			buf.Write(ip.AsSlice())
			buf.Write(binary.BigEndian.AppendUint16(nil, uint16(port)))
		}
	}
	return buf.Bytes(), nil
}

func worldPublicKey(secret []byte) ([]byte, error) {
	if len(secret) != 64 {
		return nil, errors.New("invalid Planet signing key length")
	}
	dh, err := ecdh.X25519().NewPrivateKey(secret[:32])
	if err != nil {
		return nil, err
	}
	sign := ed25519.NewKeyFromSeed(secret[32:]).Public().(ed25519.PublicKey)
	return append(dh.PublicKey().Bytes(), sign...), nil
}

// World::serialize(forSign=true) surrounds the unsigned fields with two
// eight-byte sentinels. ZeroTier ECC signs the first half of their SHA-512.
func signPlanet(id, rev uint64, secret, tail []byte) ([]byte, error) {
	pub, err := worldPublicKey(secret)
	if err != nil {
		return nil, err
	}
	head := binary.BigEndian.AppendUint64([]byte{1}, id)
	head = binary.BigEndian.AppendUint64(head, rev)
	head = append(head, pub...)
	h := sha512.New()
	h.Write(bytes.Repeat([]byte{0x7f}, 8))
	h.Write(head)
	h.Write(tail)
	h.Write(bytes.Repeat([]byte{0xf7}, 8))
	digest := h.Sum(nil)[:32]
	out := append(head, ed25519.Sign(ed25519.NewKeyFromSeed(secret[32:]), digest)...)
	out = append(out, digest...)
	return append(out, tail...), nil
}

func parsePlanet(data []byte) (*planetWorld, error) {
	const bodyOffset = worldHeader + worldSignature
	invalid := errors.New("invalid ZeroTier Planet file")
	if len(data) <= bodyOffset || data[0] != 1 {
		return nil, invalid
	}
	w := &planetWorld{ID: strconv.FormatUint(binary.BigEndian.Uint64(data[1:9]), 16), Timestamp: binary.BigEndian.Uint64(data[9:17]), signer: data[17:worldHeader]}
	w.Official = officialPlanetID(binary.BigEndian.Uint64(data[1:9]))
	b := bytes.NewReader(data[bodyOffset:])
	count, _ := b.ReadByte()
	if count == 0 || count > 4 {
		return nil, invalid
	}
	for range int(count) {
		var id [71]byte
		if _, err := io.ReadFull(b, id[:]); err != nil || id[5] != 0 || id[70] != 0 {
			return nil, invalid
		}
		root := planetRoot{Identity: fmt.Sprintf("%x:0:%x", id[:5], id[6:70]), Endpoints: []string{}}
		n, err := b.ReadByte()
		if err != nil || n > 32 {
			return nil, invalid
		}
		for range int(n) {
			family, _ := b.ReadByte()
			var ip netip.Addr
			switch family {
			case 4:
				var a [4]byte
				if _, err = io.ReadFull(b, a[:]); err != nil {
					return nil, invalid
				}
				ip = netip.AddrFrom4(a)
			case 6:
				var a [16]byte
				if _, err = io.ReadFull(b, a[:]); err != nil {
					return nil, invalid
				}
				ip = netip.AddrFrom16(a)
			default:
				return nil, invalid
			}
			var port uint16
			if err = binary.Read(b, binary.BigEndian, &port); err != nil {
				return nil, invalid
			}
			root.Endpoints = append(root.Endpoints, fmt.Sprintf("%s/%d", ip, port))
		}
		w.Roots = append(w.Roots, root)
	}
	if b.Len() != 0 {
		return nil, invalid
	}
	return w, nil
}

func readPlanet(home string) ([]byte, *planetWorld, error) {
	f, err := os.OpenFile(filepath.Join(home, "planet"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxWorldSize {
		return nil, nil, errors.New("invalid Planet file type or size")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxWorldSize+1))
	if err != nil {
		return nil, nil, err
	}
	w, err := parsePlanet(b)
	return b, w, err
}

func (a *App) downloadPlanet(w http.ResponseWriter, r *http.Request) {
	c := a.config.daemonPaths()
	data, world, err := readPlanet(c.ZtHome)
	if err != nil || world == nil {
		setResponseLanguage(w, r)
		fail(w, &httpError{http.StatusNotFound, "Planet file not found"})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="planet"`)
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "planet", time.Time{}, bytes.NewReader(data))
}

type planetInfo struct {
	World         *planetWorld `json:"world"`
	LocalIdentity string       `json:"localIdentity"`
	RestartError  string       `json:"restartError,omitempty"`
}

func localPlanetInfo(c daemonConfig) (planetInfo, error) {
	_, world, err := readPlanet(c.ZtHome)
	if err != nil {
		return planetInfo{}, err
	}
	p, err := os.ReadFile(filepath.Join(c.ZtHome, "identity.public"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return planetInfo{}, err
	}
	// Only return a public identity even if the file was misconfigured.
	id := strings.TrimSpace(string(p))
	if id != "" {
		if _, err = publicRootIdentity(id); err != nil {
			return planetInfo{}, errors.New("identity.public is not a public ZeroTier identity")
		}
	}
	return planetInfo{World: world, LocalIdentity: id}, nil
}

func officialPlanetID(id uint64) bool { return id == 149604618 || id == 227883110 }

func (a *App) installPlanet(c daemonConfig, roots []planetRoot) (*planetWorld, error) {
	tail, err := worldRoots(roots)
	if err != nil {
		return nil, &httpError{400, err.Error()}
	}
	_, previous, err := readPlanet(c.ZtHome)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(c.ZtHome); err != nil || !st.IsDir() {
		return nil, errors.New("ZeroTier working directory is unavailable")
	}
	keyPath := filepath.Join(a.Dir, "planet-signing.key")
	key, err := os.ReadFile(keyPath)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return nil, err
	}
	now := uint64(time.Now().UnixMilli())
	var id uint64
	if previous != nil {
		id, _ = strconv.ParseUint(previous.ID, 16, 64)
		if officialPlanetID(id) {
			id = 0
		} else {
			if missing {
				return nil, &httpError{409, "The signing key for this custom Planet is missing"}
			}
			pub, err := worldPublicKey(key)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(pub, previous.signer) {
				return nil, &httpError{409, "The signing key does not match this custom Planet"}
			}
			now = max(now, previous.Timestamp+1)
		}
	}
	if missing {
		key = make([]byte, 64)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		if err = replaceFile(keyPath, key, 0600); err != nil {
			return nil, err
		}
	}
	for id == 0 || officialPlanetID(id) {
		var b [4]byte
		if _, err = rand.Read(b[:]); err != nil {
			return nil, err
		}
		id = uint64(binary.BigEndian.Uint32(b[:]))
	}
	data, err := signPlanet(id, now, key, tail)
	if err != nil {
		return nil, err
	}
	current, err := parsePlanet(data)
	if err != nil {
		return nil, err
	}
	if err = replaceFile(filepath.Join(c.ZtHome, "planet"), data, 0644); err != nil {
		return nil, err
	}
	return current, nil
}

func (a *App) registerPlanet(m *http.ServeMux) {
	m.HandleFunc("GET /api/planet", func(w http.ResponseWriter, r *http.Request) {
		c := a.config.daemonPaths()
		p, err := localPlanetInfo(c)
		if err != nil {
			fail(w, err)
			return
		}
		send(w, 200, p)
	})
	m.HandleFunc("POST /api/planet", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Roots []planetRoot `json:"roots"`
		}
		if !decode(w, r, &input) {
			return
		}
		a.serviceMu.Lock()
		defer a.serviceMu.Unlock()
		c := a.config.daemonPaths()
		current, err := a.installPlanet(c, input.Roots)
		if err != nil {
			fail(w, err)
			return
		}
		result := planetInfo{World: current}
		if err = controlDaemon(c, "restart"); err != nil {
			result.RestartError = localizedText(w, err.Error())
		}
		send(w, 200, result)
	})
}
