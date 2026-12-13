package admin

type SetCoverRequest struct {
	CoverURL string `json:"cover_url"`
}

type PublicStatsResponse struct {
	TotalUsers       int `json:"total_users"`
	TotalBooks       int `json:"total_books"`
	TotalRequests    int `json:"total_requests"`
	AcceptedRequests int `json:"accepted_requests"`
}

type BookSearchResult struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	CoverURL string `json:"cover_url"`
}
