package main

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const ( 
	peerID = "-GO0001-123456789012"
	port = "6881"
)

type DecodeRes struct {
	res     interface{}
	nextIdx int
}

type Torrent struct {
	dataBytes	[]byte
	announce	string
	infoDict	map[string]interface{}
}

func (t *Torrent) ReadTorrent(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Println(err)
		return err
	}

	t.dataBytes = data

	return nil

}

func (t* Torrent) DecodeBencode() (DecodeRes, error) {
	decoded, err := decodeBencode(string(t.dataBytes))
	if err != nil {
		return DecodeRes{}, err
	}

	return decoded, nil
}

func (t *Torrent) DecodeTorrent() error {
	decoded, err := t.DecodeBencode()
	if err != nil {
		return err
	}
	mp, ok := decoded.res.(map[string]interface{})
	if !ok {
		return fmt.Errorf("torrent is not of type dictionary, got=%T", decoded.res)
	}

	announce, ok  := mp["announce"].(string)
	if !ok {
		return fmt.Errorf("announce is not of type string, got=%T", mp["announce"])
	}
	t.announce = announce

	infoDict, ok := mp["info"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("interface is not of type dictionary. got=%T", decoded.res)

	}
	t.infoDict = infoDict
	return nil
}

func (t* Torrent) GetInfoHash() (string, error) {
	if t.infoDict == nil {
		return "", fmt.Errorf("empty infoDict. Try decoding torrent first")
	}
	encodedInfoDict, err := encodeBencode(DecodeRes{res: t.infoDict})
	if err != nil {
		return "", fmt.Errorf("%s", err)
	}

	return encodedInfoDict, nil
}

func (t* Torrent) GetSHA1InfoHash() ([20]byte, error) {
	if t.infoDict == nil {
		return [20]byte{}, fmt.Errorf("empty infoDict. Try decoding torrent first")
	}
	encodedInfoDict, err := t.GetInfoHash()
	if err != nil {
		return [20]byte{}, err
	}
	infoHash := sha1.Sum([]byte(encodedInfoDict))
	return infoHash, nil
}

func (t* Torrent) GetPieceLength() (int, error) {
	if t.infoDict == nil {
		return -1, fmt.Errorf("empty infoDict. Try decoding torrent first")
	}

	pieceLength, ok := t.infoDict["piece length"].(int)
	if !ok {
		return -1, fmt.Errorf("pieceLength is not of type int, got=%T", t.infoDict["piece length"])
	}

	return pieceLength, nil
}

func (t* Torrent) GetPieces() ([][]byte, error) {
	if t.infoDict == nil {
		return nil, fmt.Errorf("empty infoDict. Try decoding torrent first")
	}
	piecesStr, ok := t.infoDict["pieces"].(string)
	if !ok {
		return nil, fmt.Errorf("pieces is not of type int, got=%T", t.infoDict["pieces"])
	}

	idx := 0
	pieces := make([][]byte, 0)

	for idx + 20 <= len(piecesStr) {
		pieces = append(pieces, []byte(piecesStr[idx:idx+20]))
		idx += 20
	}

	return pieces, nil
}


func errorAt(pos int, format string, args ...interface{}) error {
	return fmt.Errorf("at byte %d: %s", pos, fmt.Sprintf(format, args...))
}

func decodeBencodeString(bencodedString string, pos int) (DecodeRes, error) {
	res := DecodeRes{}
	firstColonIndex := strings.Index(bencodedString, ":")
	if firstColonIndex == -1 {
		return res, errorAt(pos, "invalid string: missing ':' after length")
	}

	lengthStr := bencodedString[:firstColonIndex]
	length, err := strconv.Atoi(lengthStr)
	if err != nil {
		return res, errorAt(pos, "invalid string length %q", lengthStr)
	}
	if length < 0 {
		return res, errorAt(pos, "invalid string length %d", length)
	}

	start := firstColonIndex + 1
	end := start + length
	if end > len(bencodedString) {
		return res, errorAt(pos, "string length %d exceeds the %d bytes remaining",
			length, len(bencodedString)-start)
	}

	return DecodeRes{res: bencodedString[start:end], nextIdx: end}, nil
}

func decodeBencodeInt(bencodedString string, pos int) (DecodeRes, error) {
	res := DecodeRes{}
	eIdx := strings.Index(bencodedString, "e")
	if eIdx == -1 {
		return res, errorAt(pos, "invalid integer: missing closing 'e'")
	}

	numStr := bencodedString[1:eIdx]
	val, err := strconv.Atoi(numStr)
	if err != nil {
		return res, errorAt(pos, "invalid integer %q", numStr)
	}

	return DecodeRes{res: val, nextIdx: eIdx + 1}, nil
}

func decodeBencodeList(bencodedString string, pos int) (DecodeRes, error) {
	decodedValues := []interface{}{}
	idx := 1
	for {
		if idx >= len(bencodedString) {
			return DecodeRes{}, errorAt(pos, "list is missing its closing 'e'")
		}
		if bencodedString[idx] == 'e' {
			break
		}
		val, err := decodeAt(bencodedString[idx:], pos+idx)
		if err != nil {
			return DecodeRes{}, err
		}
		decodedValues = append(decodedValues, val.res)
		idx += val.nextIdx
	}
	return DecodeRes{res: decodedValues, nextIdx: idx + 1}, nil
}

func decodeBencodeDict(bencodedString string, pos int) (DecodeRes, error) {
	decodedMap := make(map[string]interface{})
	idx := 1
	for {
		if idx >= len(bencodedString) {
			return DecodeRes{}, errorAt(pos, "dictionary is missing its closing 'e'")
		}
		if bencodedString[idx] == 'e' {
			break
		}
		key, err := decodeAt(bencodedString[idx:], pos + idx)
		if err != nil {
			return DecodeRes{}, err
		}

		keyStr, ok := key.res.(string)
		if !ok {
			return DecodeRes{}, errorAt(pos, "dictionary key type is not string. got=%T, val=%v", key.res, key.res)
		}

		idx += key.nextIdx

		value, err := decodeAt(bencodedString[idx:], pos + idx)
		if err != nil {
			return DecodeRes{}, err
		}
		decodedMap[keyStr] = value.res
		idx += value.nextIdx

	}
	return DecodeRes{res: decodedMap, nextIdx: idx + 1}, nil
}

func decodeBencode(bencodedString string) (DecodeRes, error) {
	return decodeAt(bencodedString, 0)
}

func decodeAt(bencodedString string, pos int) (DecodeRes, error) {
	if len(bencodedString) == 0 {
		return DecodeRes{}, errorAt(pos, "unexpected end of input")
	}

	switch first := bencodedString[0]; {
	case unicode.IsDigit(rune(first)):
		return decodeBencodeString(bencodedString, pos)
	case first == 'i':
		return decodeBencodeInt(bencodedString, pos)
	case first == 'l':
		return decodeBencodeList(bencodedString, pos)
	case first == 'd':
		return decodeBencodeDict(bencodedString, pos)
	default:
		return DecodeRes{}, errorAt(pos, "unexpected character %q", first)
	}
}

/*
string => len:value
integer => i52e
list =>  l5:helloi52ee
map => d<eles>e
*/

func encodeString(value string) (string, error) {
	str := strconv.Itoa(len(value)) + ":" + value
	return str, nil
}

func encodeInteger(value int) (string, error) {
	str := "i" + strconv.Itoa(value) + "e"
	return str, nil
}

func encodeList(value []interface{}) (string, error) {
	var str string
	str += "l"
	for _, ele := range value {
		val, err := encodeBencode(DecodeRes{res: ele})
		if err != nil {
			return "", err
		}
		str += val
	}
	str += "e"
	return str, nil
}

func encodeMap(value map[string]interface{}) (string, error) {
	var str string
	str += "d"

	keys := make([]string, 0)
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		val := value[key]
		keyStr, err := encodeString(key)
		if err != nil {
			return "", err
		}
		str += keyStr
		valeStr, err := encodeBencode(DecodeRes{res: val})
		if err != nil {
			return "", err
		}
		str += valeStr
	}
	str += "e"
	return str, nil 
}

func encodeBencode(decoded DecodeRes) (string, error) {
	res := decoded.res

	valInt, ok := res.(int)
	if ok {
		return encodeInteger(valInt)
	}

	valString, ok := res.(string)
	if ok {
		return encodeString(valString)
	}

	valList, ok := res.([]interface{})
	if ok {
		return encodeList(valList)
	}

	valMap, ok := res.(map[string]interface{})
	if ok {
		return encodeMap(valMap)
	}

	return "", fmt.Errorf("error encoding the list")
}

func main() {
	command := os.Args[1]

	var torrent Torrent

	switch command {
	case "decode":
		bencodedValue := os.Args[2]
		decoded, err := decodeBencode(bencodedValue)
		if err != nil {
			fmt.Println(err)
			return
		}
		jsonOutput, _ := json.Marshal(decoded.res)
		fmt.Println(string(jsonOutput))

	case "info":
		err := torrent.ReadTorrent(os.Args[2])
		if err != nil {
			fmt.Println(err)
			return
		}

		err = torrent.DecodeTorrent()
		if err != nil {
			fmt.Println(err)
			return
		}

		announce := torrent.announce
		infoDict := torrent.infoDict
		infoHash, err := torrent.GetSHA1InfoHash()
		pieceLength, err := torrent.GetPieceLength()
		pieces, err := torrent.GetPieces()

		if err != nil {
			fmt.Println(err)
			return
		}

		fmt.Printf("Tracker URL: %s\n", announce)
		fmt.Printf("Length: %d\n", infoDict["length"])
		fmt.Printf("Info Hash: %x\n", infoHash)
		fmt.Printf("Piece Length: %d\n", pieceLength)
		fmt.Printf("Piece Hashes:\n")
		for _, hash := range pieces {
			fmt.Printf("%x\n", hash)
		}
	case "peers":
		err := torrent.ReadTorrent(os.Args[2])
		if err != nil {
			fmt.Println(err)
			return
		}

		err = torrent.DecodeTorrent()
		if err != nil {
			fmt.Println(err)
			return
		}

		params := url.Values{}

		/* url */
		trackerUrl := torrent.announce

		/* info hash */
		infoHash, err := torrent.GetSHA1InfoHash()
		if err != nil {
			fmt.Println(err)
			return
		}
		params.Set("info_hash", string(infoHash[:]))

		/* peer id */
		params.Set("peer_id", peerID)

		/* port */
		params.Set("port", port)

		/* uploaded */
		params.Set("uploaded", "0")

		/* downloaded */
		params.Set("downloaded", "0")

		/* left */
		length, ok := torrent.infoDict["length"].(int)
		if !ok {
			fmt.Printf("length not of type int, got=%T\n", torrent.infoDict["length"])
			return
		}
		params.Set("left", strconv.Itoa(length))

		/* compact */
		params.Set("compact", "1")


		resp, err := http.Get(trackerUrl + "?" + params.Encode())
		if err != nil {
			fmt.Println(err)
			return
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			fmt.Println(err)
			return
		}

		respStruct, err := decodeBencode(string(body))
		if err != nil {
			fmt.Println(err)
			return
		}

		respDict, ok := respStruct.res.(map[string]interface{})
		if !ok {
			fmt.Printf("response body not a dictionary, got=%T\n", respStruct.res)
			return
		}

		peersStr , ok:= respDict["peers"].(string)
		if !ok {
			fmt.Printf("peers not of type string, got=%T\n", respDict["peers"])
			return
		}

		peers := make([]string, 0)

		for idx := 0; idx+6 <= len(peersStr); idx += 6 {
			peer := ""
			for i := 0; i < 4; i++ {
				peer += strconv.Itoa(int(peersStr[idx+i]))
				peer += "."
			}
			peer = peer[:len(peer)-1] 

			peerPort := int(peersStr[idx+4])*256 + int(peersStr[idx+5])
			peer += ":" + strconv.Itoa(peerPort)

			peers = append(peers, peer)
		}

		for _, peer := range peers {
			fmt.Println(peer)
		}

	default:
		fmt.Println("Unknown command: " + command)
		os.Exit(1)
	}
}
