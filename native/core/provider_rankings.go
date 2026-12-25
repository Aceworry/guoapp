package core

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"
)

const rankingCacheTTL = 5 * time.Minute

type rankingBoard struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	Name        string `json:"name"`
	Description string `json:"description"`
	path        string
	upstreamKey string
}

var rankingBoards = []rankingBoard{
	{ID: "huangguo-hot", Source: sourceHuangguoAI, Name: "热播榜", Description: "黄果站点热播 TOP 20；每日更新。", path: "hot"},
	{ID: "huangguo-recommend", Source: sourceHuangguoAI, Name: "推荐榜", Description: "黄果站点推荐 TOP 20。", path: "recommend"},
	{ID: "huangguo-potential", Source: sourceHuangguoAI, Name: "潜力榜", Description: "黄果站点潜力 TOP 20。", path: "potential"},
	{ID: "huangju-hot", Source: sourceHuangju, Name: "热门榜", Description: "剧果目录热门顺序，按源站返回顺序展示。"},
	{ID: "huangju-new", Source: sourceHuangju, Name: "最新榜", Description: "剧果最新目录顺序，按源站返回顺序展示。", path: huangjuNewestCategory},
}

type rankingItem struct {
	Rank   int    `json:"rank"`
	Drama  Drama  `json:"drama"`
	Metric string `json:"metric,omitempty"`
}

type rankingPage struct {
	BoardID     string        `json:"boardId"`
	Page        int           `json:"page"`
	Items       []rankingItem `json:"items"`
	HasMore     bool          `json:"hasMore"`
	TotalPages  int           `json:"totalPages,omitempty"`
	UpdatedText string        `json:"updatedText,omitempty"`
	FetchedAt   time.Time     `json:"fetchedAt"`
	Stale       bool          `json:"stale,omitempty"`
	Warning     string        `json:"warning,omitempty"`
}

type rankingCall struct {
	done chan struct{}
	page rankingPage
	err  error
}

type rankingCache struct {
	mu      sync.Mutex
	pages   map[string]rankingPage
	pending map[string]*rankingCall
}

func findRankingBoard(id string) (rankingBoard, bool) {
	for _, board := range rankingBoards {
		if board.ID == id {
			return board, true
		}
	}
	return rankingBoard{}, false
}

func cloneRankingPage(page rankingPage) rankingPage {
	page.Items = append([]rankingItem{}, page.Items...)
	return page
}

func singlePageRankingBoard(board rankingBoard) bool {
	return board.Source == sourceHuangguoAI
}

func rankingDramaWithoutImages(drama Drama) Drama {
	drama.Cover, drama.CoverURL, drama.CoverURLSnake = nil, nil, nil
	drama.Image, drama.ImageURL, drama.ImageURLSnake = nil, nil, nil
	drama.Img, drama.Pic, drama.Picture = nil, nil, nil
	drama.Poster, drama.Thumb, drama.Thumbnail = nil, nil, nil
	return drama
}

func (d *Downloader) loadRankingPage(ctx context.Context, board rankingBoard, page int, refresh bool) (rankingPage, error) {
	key := board.ID + ":" + strconv.Itoa(page)
	d.rankings.mu.Lock()
	if d.rankings.pages == nil {
		d.rankings.pages = map[string]rankingPage{}
	}
	if d.rankings.pending == nil {
		d.rankings.pending = map[string]*rankingCall{}
	}
	cached, found := d.rankings.pages[key]
	if found && !refresh && time.Since(cached.FetchedAt) < rankingCacheTTL {
		d.rankings.mu.Unlock()
		return cloneRankingPage(cached), nil
	}
	if pending := d.rankings.pending[key]; pending != nil {
		d.rankings.mu.Unlock()
		select {
		case <-ctx.Done():
			return rankingPage{}, ctx.Err()
		case <-pending.done:
			if pending.err != nil {
				if found {
					stale := cloneRankingPage(cached)
					stale.Stale, stale.Warning = true, "榜单刷新失败，暂显示上次结果："+publicError(pending.err).Error()
					return stale, nil
				}
				return rankingPage{}, pending.err
			}
			return cloneRankingPage(pending.page), nil
		}
	}
	pending := &rankingCall{done: make(chan struct{})}
	d.rankings.pending[key] = pending
	d.rankings.mu.Unlock()

	result, err := d.fetchRankingPage(ctx, board, page)
	if err == nil {
		result.BoardID = board.ID
		result.Page = page
		result.FetchedAt = time.Now()
		for i := range result.Items {
			result.Items[i].Drama = rankingDramaWithoutImages(result.Items[i].Drama)
		}
	}
	d.rankings.mu.Lock()
	if err == nil {
		if len(d.rankings.pages) > 40 {
			for k, v := range d.rankings.pages {
				if time.Since(v.FetchedAt) > rankingCacheTTL {
					delete(d.rankings.pages, k)
				}
			}
		}
		d.rankings.pages[key] = cloneRankingPage(result)
		d.writeRankingCacheLocked()
	}
	pending.page, pending.err = result, err
	delete(d.rankings.pending, key)
	close(pending.done)
	d.rankings.mu.Unlock()
	if err != nil {
		if found {
			stale := cloneRankingPage(cached)
			stale.Stale, stale.Warning = true, "榜单刷新失败，暂显示上次结果："+publicError(err).Error()
			return stale, nil
		}
		return rankingPage{}, err
	}
	return result, err
}

func (d *Downloader) fetchRankingPage(ctx context.Context, board rankingBoard, page int) (rankingPage, error) {
	switch board.Source {
	case sourceHuangguoAI:
		return newHuangguoAIClient(d).fetchRanking(ctx, board, page)
	case sourceHuangju:
		return d.fetchCatalogRankingPage(ctx, board, page)
	default:
		return rankingPage{}, fmt.Errorf("不支持的榜单站源 %s", board.Source)
	}
}

func (d *Downloader) fetchCatalogRankingPage(ctx context.Context, board rankingBoard, page int) (rankingPage, error) {
	if singlePageRankingBoard(board) && page != 1 {
		return rankingPage{}, errors.New("该榜单只有一页")
	}
	items, more, err := d.fetchHuangjuCatalogPage(ctx, page, board.path, "")
	if err != nil {
		return rankingPage{}, err
	}
	result := rankingPage{Items: make([]rankingItem, 0, len(items)), HasMore: more}
	for index, drama := range items {
		result.Items = append(result.Items, rankingItem{Rank: (page-1)*20 + index + 1, Drama: rankingDramaWithoutImages(drama)})
	}
	return result, nil
}
