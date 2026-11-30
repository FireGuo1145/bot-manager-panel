package service

import (
	"bufio"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/FireGuo/bot-manager/backend/internal/model"
	"gorm.io/gorm"
)

type WordFilterService struct {
	db *gorm.DB
}

func NewWordFilterService(db *gorm.DB) *WordFilterService {
	return &WordFilterService{db: db}
}

type TXTImportResult struct {
	TotalLines int      `json:"total_lines"`
	Imported   int      `json:"imported"`
	Skipped    int      `json:"skipped"`
	Errors     []string `json:"errors,omitempty"`
}

func (s *WordFilterService) List(groupOpenID, keyword string) ([]model.BlockedWord, error) {
	q := s.db.Where("group_openid = ?", groupOpenID)
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("word LIKE ? OR category LIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	var words []model.BlockedWord
	err := q.Order("id DESC").Find(&words).Error
	return words, err
}

func (s *WordFilterService) Create(w *model.BlockedWord) error {
	w.Word = strings.TrimSpace(w.Word)
	if w.Word == "" {
		return fmt.Errorf("屏蔽词不能为空")
	}
	if w.MatchType == "" {
		w.MatchType = "contains"
	}
	if w.MatchType == "regex" {
		if _, err := regexp.Compile(w.Word); err != nil {
			return fmt.Errorf("正则表达式无效: %w", err)
		}
	}
	if w.Weight <= 0 {
		w.Weight = 1
	}
	return s.db.Create(w).Error
}

func (s *WordFilterService) Update(groupOpenID string, id uint, patch map[string]any) (*model.BlockedWord, error) {
	var existing model.BlockedWord
	if err := s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).First(&existing).Error; err != nil {
		return nil, err
	}
	if mt, ok := patch["match_type"].(string); ok && mt == "regex" {
		word := existing.Word
		if w, ok := patch["word"].(string); ok {
			word = w
		}
		if _, err := regexp.Compile(word); err != nil {
			return nil, fmt.Errorf("正则表达式无效: %w", err)
		}
	}
	if err := s.db.Model(&existing).Updates(patch).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *WordFilterService) Delete(groupOpenID string, id uint) error {
	return s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).Delete(&model.BlockedWord{}).Error
}

func (s *WordFilterService) ClearAll(groupOpenID string) error {
	return s.db.Where("group_openid = ?", groupOpenID).Delete(&model.BlockedWord{}).Error
}

// ImportTXT imports blocked words from plain text (.txt).
// Supports either one word per line, or extended syntax: word|weight|match_type|category
func (s *WordFilterService) ImportTXT(groupOpenID, content, defaultMatchType, defaultCategory string, defaultWeight int) (*TXTImportResult, error) {
	if defaultMatchType == "" {
		defaultMatchType = "contains"
	}
	if defaultWeight <= 0 {
		defaultWeight = 1
	}

	// Load existing words to deduplicate
	var existing []model.BlockedWord
	if err := s.db.Where("group_openid = ?", groupOpenID).Find(&existing).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(existing))
	for _, w := range existing {
		seen[strings.ToLower(w.Word)+"|"+w.MatchType] = struct{}{}
	}

	// Strip UTF-8 BOM if present
	content = strings.TrimPrefix(content, "\ufeff")

	res := &TXTImportResult{}
	toInsert := make([]model.BlockedWord, 0)
	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		res.TotalLines++

		word := line
		weight := defaultWeight
		matchType := defaultMatchType
		category := defaultCategory

		if strings.Contains(line, "|") {
			parts := strings.Split(line, "|")
			word = strings.TrimSpace(parts[0])
			if len(parts) >= 2 && strings.TrimSpace(parts[1]) != "" {
				if n, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && n > 0 {
					weight = n
				}
			}
			if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
				mt := strings.ToLower(strings.TrimSpace(parts[2]))
				if mt == "contains" || mt == "exact" || mt == "regex" {
					matchType = mt
				}
			}
			if len(parts) >= 4 {
				category = strings.TrimSpace(parts[3])
			}
		}

		if word == "" {
			res.Skipped++
			continue
		}
		if matchType == "regex" {
			if _, err := regexp.Compile(word); err != nil {
				res.Skipped++
				res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行正则无效: %s", lineNum, word))
				continue
			}
		}

		key := strings.ToLower(word) + "|" + matchType
		if _, exists := seen[key]; exists {
			res.Skipped++
			continue
		}
		seen[key] = struct{}{}
		toInsert = append(toInsert, model.BlockedWord{
			GroupOpenID: groupOpenID,
			Word:        word,
			MatchType:   matchType,
			Weight:      weight,
			Category:    category,
			Enabled:     true,
		})
	}

	if len(toInsert) > 0 {
		if err := s.db.CreateInBatches(toInsert, 200).Error; err != nil {
			return nil, err
		}
		res.Imported = len(toInsert)
	}
	return res, nil
}

func (s *WordFilterService) ExportTXT(groupOpenID string) (string, error) {
	words, err := s.List(groupOpenID, "")
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString("# 格式：屏蔽词 或 屏蔽词|权重|匹配模式(contains/exact/regex)|分类\n")
	for _, w := range words {
		if w.Weight == 1 && w.MatchType == "contains" && w.Category == "" {
			sb.WriteString(w.Word + "\n")
		} else {
			sb.WriteString(fmt.Sprintf("%s|%d|%s|%s\n", w.Word, w.Weight, w.MatchType, w.Category))
		}
	}
	return sb.String(), nil
}

// MatchMessage checks text against all enabled blocked words for the group.
func (s *WordFilterService) MatchMessage(groupOpenID, text string) ([]model.BlockedWord, int, error) {
	var words []model.BlockedWord
	if err := s.db.Where("group_openid = ? AND enabled = ?", groupOpenID, true).Find(&words).Error; err != nil {
		return nil, 0, err
	}

	lowerText := strings.ToLower(text)
	trimmedLower := strings.TrimSpace(lowerText)
	var matched []model.BlockedWord
	totalPoints := 0

	for _, w := range words {
		hit := false
		switch w.MatchType {
		case "exact":
			hit = trimmedLower == strings.ToLower(strings.TrimSpace(w.Word))
		case "regex":
			if re, err := regexp.Compile(w.Word); err == nil {
				hit = re.MatchString(text)
			}
		default: // contains
			hit = strings.Contains(lowerText, strings.ToLower(w.Word))
		}
		if hit {
			matched = append(matched, w)
			pts := w.Weight
			if pts <= 0 {
				pts = 1
			}
			totalPoints += pts
		}
	}
	return matched, totalPoints, nil
}
