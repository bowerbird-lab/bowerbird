package aisearch

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
)

type clipTokenizer struct {
	vocab       map[string]int
	bpeRanks    map[bpePair]int
	byteEncoder [256]rune
	bosID       int
	eosID       int
	maxLen      int
	tokenRe     *regexp.Regexp
	cacheMu     sync.RWMutex
	cache       map[string][]string
}

type bpePair struct {
	first  string
	second string
}

func loadCLIPTokenizer(vocabPath, mergesPath string, maxLen int) (*clipTokenizer, error) {
	vocabBytes, err := os.ReadFile(vocabPath)
	if err != nil {
		return nil, fmt.Errorf("read vocab: %w", err)
	}
	vocab := make(map[string]int, 50000)
	if err := json.Unmarshal(vocabBytes, &vocab); err != nil {
		return nil, fmt.Errorf("parse vocab: %w", err)
	}
	mergesFile, err := os.Open(mergesPath)
	if err != nil {
		return nil, fmt.Errorf("open merges: %w", err)
	}
	defer mergesFile.Close()

	bpeRanks := make(map[bpePair]int, 50000)
	scanner := bufio.NewScanner(mergesFile)
	rank := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, " ")
		if len(parts) != 2 {
			continue
		}
		bpeRanks[bpePair{first: parts[0], second: parts[1]}] = rank
		rank++
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan merges: %w", err)
	}

	bosID, ok := vocab["<|startoftext|>"]
	if !ok {
		bosID = 49406
	}
	eosID, ok := vocab["<|endoftext|>"]
	if !ok {
		eosID = 49407
	}
	if maxLen <= 0 {
		maxLen = 77
	}

	re := regexp.MustCompile(`(?i)<\|startoftext\|>|<\|endoftext\|>|'s|'t|'re|'ve|'m|'ll|'d|[\p{L}]+|[\p{N}]|[^\s\p{L}\p{N}]+`)
	return &clipTokenizer{
		vocab:       vocab,
		bpeRanks:    bpeRanks,
		byteEncoder: buildCLIPBytesToUnicode(),
		bosID:       bosID,
		eosID:       eosID,
		maxLen:      maxLen,
		tokenRe:     re,
		cache:       make(map[string][]string, 4096),
	}, nil
}

func buildCLIPBytesToUnicode() [256]rune {
	var table [256]rune
	var assigned [256]bool
	for b := int('!'); b <= int('~'); b++ {
		table[b] = rune(b)
		assigned[b] = true
	}
	for b := 0xA1; b <= 0xAC; b++ {
		table[b] = rune(b)
		assigned[b] = true
	}
	for b := 0xAE; b <= 0xFF; b++ {
		table[b] = rune(b)
		assigned[b] = true
	}
	n := 0
	for b := 0; b < 256; b++ {
		if !assigned[b] {
			table[b] = rune(256 + n)
			n++
		}
	}
	return table
}

func (t *clipTokenizer) Encode(text string) []int {
	cleaned := strings.ToLower(strings.Join(strings.Fields(text), " "))
	ids := make([]int, 0, t.maxLen)
	ids = append(ids, t.bosID)
	matches := t.tokenRe.FindAllString(cleaned, -1)
	for _, m := range matches {
		if m == "<|startoftext|>" {
			ids = append(ids, t.bosID)
			continue
		}
		if m == "<|endoftext|>" {
			ids = append(ids, t.eosID)
			continue
		}
		var encoded strings.Builder
		encoded.Grow(len(m) * 2)
		for i := 0; i < len(m); i++ {
			encoded.WriteRune(t.byteEncoder[m[i]])
		}
		for _, tok := range t.bpe(encoded.String()) {
			if id, ok := t.vocab[tok]; ok {
				ids = append(ids, id)
			}
		}
		if len(ids) >= t.maxLen-1 {
			break
		}
	}
	if len(ids) >= t.maxLen {
		ids = ids[:t.maxLen-1]
	}
	ids = append(ids, t.eosID)
	return ids
}

func (t *clipTokenizer) bpe(token string) []string {
	t.cacheMu.RLock()
	if cached, ok := t.cache[token]; ok {
		t.cacheMu.RUnlock()
		return cached
	}
	t.cacheMu.RUnlock()

	runes := []rune(token)
	if len(runes) == 0 {
		return nil
	}
	word := make([]string, len(runes))
	for i := 0; i < len(runes)-1; i++ {
		word[i] = string(runes[i])
	}
	word[len(runes)-1] = string(runes[len(runes)-1]) + "</w>"

	for len(word) > 1 {
		bestRank := math.MaxInt
		var bestPair bpePair
		for i := 0; i < len(word)-1; i++ {
			p := bpePair{first: word[i], second: word[i+1]}
			if r, ok := t.bpeRanks[p]; ok && r < bestRank {
				bestRank = r
				bestPair = p
			}
		}
		if bestRank == math.MaxInt {
			break
		}
		next := make([]string, 0, len(word))
		for i := 0; i < len(word); {
			if i < len(word)-1 && word[i] == bestPair.first && word[i+1] == bestPair.second {
				next = append(next, bestPair.first+bestPair.second)
				i += 2
			} else {
				next = append(next, word[i])
				i++
			}
		}
		word = next
	}

	t.cacheMu.Lock()
	if len(t.cache) < 16384 {
		t.cache[token] = word
	}
	t.cacheMu.Unlock()
	return word
}
