package main

import "time"

// SearchHistoryItem — один запис історії для фронтенду.
type SearchHistoryItem struct {
	Query       string `json:"query"`
	ProjectType string `json:"projectType"`
	ResultCount int    `json:"resultCount"`
	SearchedAt  string `json:"searchedAt"`
}

// GetSearchHistory повертає історію пошуку, найновіші записи першими.
func (a *App) GetSearchHistory() []SearchHistoryItem {
	st := a.bookmarksStore()
	if st == nil {
		return []SearchHistoryItem{}
	}
	entries := st.GetSearchHistory()
	out := make([]SearchHistoryItem, 0, len(entries))
	for _, e := range entries {
		out = append(out, SearchHistoryItem{
			Query:       e.Query,
			ProjectType: e.ProjectType,
			ResultCount: e.ResultCount,
			SearchedAt:  e.SearchedAt.Format(time.RFC3339),
		})
	}
	return out
}

// AddSearchHistory записує пошуковий запит, що дав результат.
func (a *App) AddSearchHistory(query, projectType string, resultCount int) error {
	st := a.bookmarksStore()
	if st == nil {
		return nil
	}
	return st.AddSearchHistory(query, projectType, resultCount)
}

// RemoveSearchHistoryEntry прибирає один запис («х» на рядку історії).
func (a *App) RemoveSearchHistoryEntry(query, projectType string) error {
	st := a.bookmarksStore()
	if st == nil {
		return nil
	}
	return st.RemoveSearchHistoryEntry(query, projectType)
}

// ClearSearchHistory очищає всю історію пошуку.
func (a *App) ClearSearchHistory() error {
	st := a.bookmarksStore()
	if st == nil {
		return nil
	}
	return st.ClearSearchHistory()
}
