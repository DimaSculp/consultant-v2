package library

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

type MemoryRepository struct {
	mu        sync.Mutex
	documents map[string]Document
	passages  []Passage
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{documents: map[string]Document{}}
}

func (r *MemoryRepository) CreateDocument(_ context.Context, d Document) (Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d.ID = uuid.NewString()
	d.CreatedAt = time.Now().UTC()
	r.documents[d.ID] = d
	return d, nil
}

func (r *MemoryRepository) GetDocument(_ context.Context, id string) (Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[id]
	if !ok {
		return Document{}, fmt.Errorf("document not found")
	}
	return d, nil
}

func (r *MemoryRepository) UpdateDocumentStatus(_ context.Context, id, status, errText string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[id]
	if !ok {
		return nil
	}
	d.Status = status
	d.ErrorText = errText
	r.documents[id] = d
	return nil
}

func (r *MemoryRepository) ListDocuments(_ context.Context, workspaceID, siteID string) ([]Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Document
	for _, d := range r.documents {
		if d.WorkspaceID == workspaceID && d.SiteID == siteID {
			out = append(out, d)
		}
	}
	return out, nil
}

func (r *MemoryRepository) DeleteDocument(_ context.Context, workspaceID, siteID, documentID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.documents[documentID]
	if !ok || d.WorkspaceID != workspaceID || d.SiteID != siteID {
		return fmt.Errorf("document not found")
	}
	delete(r.documents, documentID)
	filtered := r.passages[:0]
	for _, p := range r.passages {
		if p.DocumentID != documentID {
			filtered = append(filtered, p)
		}
	}
	r.passages = filtered
	return nil
}

func (r *MemoryRepository) ReplacePassages(_ context.Context, documentID string, passages []Passage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	filtered := r.passages[:0]
	for _, p := range r.passages {
		if p.DocumentID != documentID {
			filtered = append(filtered, p)
		}
	}
	for i := range passages {
		passages[i].ID = uuid.NewString()
		filtered = append(filtered, passages[i])
	}
	r.passages = filtered
	return nil
}

func (r *MemoryRepository) SearchPassages(_ context.Context, workspaceID, siteID string, query []float32, topK int) ([]Passage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	type scored struct {
		p Passage
		s float64
	}
	var all []scored
	for _, p := range r.passages {
		if p.WorkspaceID != workspaceID || p.SiteID != siteID {
			continue
		}
		all = append(all, scored{p: p, s: cosine(query, p.Embedding)})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].s > all[j].s })
	if topK > len(all) {
		topK = len(all)
	}
	out := make([]Passage, 0, topK)
	for i := 0; i < topK; i++ {
		out = append(out, all[i].p)
	}
	return out, nil
}

func cosine(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// HashEmbedder is a deterministic fake embedder for tests and local docker without LLM.
// Vectors are padded to 1536 dims to match library_passages.embedding.
type HashEmbedder struct{}

func (HashEmbedder) Embed(_ context.Context, inputs []string) ([][]float32, error) {
	out := make([][]float32, len(inputs))
	for i, s := range inputs {
		v := make([]float32, 1536)
		for _, r := range s {
			v[int(r)%1536] += 1
		}
		out[i] = v
	}
	return out, nil
}
