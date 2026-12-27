package regras

import (
	"encoding/binary"
	"errors"
	"io"
)

var errMP4 = errors.New("vídeo MP4 inválido")

// DuracaoMP4 lê a duração em segundos no cabeçalho do arquivo (moov/mvhd). Não confia no que o navegador informa.
func DuracaoMP4(r io.ReaderAt, tamanho int64) (int, error) {
	tipo, _, fim, err := caixa(r, 0, tamanho)
	if err != nil || tipo != "ftyp" {
		return 0, errMP4
	}
	for pos := fim; pos < tamanho; pos = fim {
		var ini int64
		if tipo, ini, fim, err = caixa(r, pos, tamanho); err != nil {
			return 0, errMP4
		}
		if tipo != "moov" {
			continue
		}
		limite := fim
		for p := ini; p < limite; p = fim {
			if tipo, ini, fim, err = caixa(r, p, limite); err != nil {
				return 0, errMP4
			}
			if tipo == "mvhd" {
				return mvhd(r, ini, fim)
			}
		}
		return 0, errMP4
	}
	return 0, errMP4
}

// caixa lê o cabeçalho de um bloco e devolve onde começa e termina o conteúdo.
func caixa(r io.ReaderAt, pos, limite int64) (tipo string, ini, fim int64, err error) {
	var b [16]byte
	if limite-pos < 8 {
		return "", 0, 0, errMP4
	}
	if _, err := r.ReadAt(b[:8], pos); err != nil {
		return "", 0, 0, errMP4
	}
	n, cab := int64(binary.BigEndian.Uint32(b[:4])), int64(8)
	switch n {
	case 0:
		n = limite - pos
	case 1:
		if _, err := r.ReadAt(b[8:16], pos+8); err != nil {
			return "", 0, 0, errMP4
		}
		v := binary.BigEndian.Uint64(b[8:16])
		if v > uint64(limite) {
			return "", 0, 0, errMP4
		}
		n, cab = int64(v), 16
	}
	if n < cab || n > limite-pos {
		return "", 0, 0, errMP4
	}
	return string(b[4:8]), pos + cab, pos + n, nil
}

func mvhd(r io.ReaderAt, ini, fim int64) (int, error) {
	b := make([]byte, 32)
	if fim-ini < 32 {
		return 0, errMP4
	}
	if _, err := r.ReadAt(b, ini); err != nil {
		return 0, errMP4
	}
	var escala uint32
	var dur uint64
	if b[0] == 1 {
		escala, dur = binary.BigEndian.Uint32(b[20:24]), binary.BigEndian.Uint64(b[24:32])
	} else {
		escala, dur = binary.BigEndian.Uint32(b[12:16]), uint64(binary.BigEndian.Uint32(b[16:20]))
	}
	if escala == 0 {
		return 0, errMP4
	}
	s := dur / uint64(escala)
	if s < 1 || s > 24*3600 {
		return 0, errMP4
	}
	return int(s), nil
}
