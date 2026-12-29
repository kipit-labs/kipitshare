package mcp

import (
	"context"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

const (
	// pageSize is how many files or shares a call gives.
	pageSize = 100
	// maxPaths is how many of a share's files are named; it may hold 10 000.
	maxPaths = 20
)

func (t *tools) addReads(srv *mcp.Server) {
	no := false
	reads := func(name, title, description string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}
	}
	add(t, srv, reads("list_files", "List files", "The library's files, newest first, 100 a page."), t.listFiles)
	add(t, srv, reads("list_shares", "List shares",
		"The shares, newest first, 100 a page: their state, downloads and end. Never their link or password: the person has them in kipitshare."), t.listShares)
	add(t, srv, reads("list_activity", "List activity",
		"What happened, newest first, 50 a page: files added, missing or deleted, downloads finished, shares changed or ended, wrong passwords."), t.listActivity)
}

// page is items from skip, at most pageSize, and what to skip for the next ones: 0 at the end.
func page[T any](items []T, skip int) ([]T, int) {
	skip = min(max(skip, 0), len(items))
	end := min(skip+pageSize, len(items))
	if end == len(items) {
		return items[skip:end], 0
	}
	return items[skip:end], end
}

type filesIn struct {
	Folder string `json:"folder,omitempty" jsonschema:"only the files under this folder, such as films/2026"`
	Query  string `json:"query,omitempty" jsonschema:"only the files whose path has this in it, capitals or not"`
	Skip   int    `json:"skip,omitempty" jsonschema:"the last answer's next, for the page after"`
}

type file struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Size      int64     `json:"size" jsonschema:"bytes"`
	AddedAt   time.Time `json:"addedAt"`
	Missing   bool      `json:"missing,omitempty" jsonschema:"gone from the disk: it can't be shared"`
	Shares    int       `json:"shares" jsonschema:"its shares not ended"`
	Downloads int       `json:"downloads" jsonschema:"its finished downloads, through any share"`
	SHA256    string    `json:"sha256,omitempty" jsonschema:"left out until computed"`
}

type filesOut struct {
	Files []file `json:"files"`
	Total int    `json:"total" jsonschema:"how many match, on every page"`
	Next  int    `json:"next,omitempty" jsonschema:"skip for the next page; left out on the last"`
}

func (t *tools) listFiles(ctx context.Context, _ domain.User, in filesIn) (filesOut, error) {
	list, err := t.Library.List(ctx)
	if err != nil {
		return filesOut{}, err
	}
	folder, query := strings.Trim(in.Folder, "/"), strings.ToLower(in.Query)
	found := []file{}
	for _, f := range list {
		if folder != "" && !strings.HasPrefix(f.Path, folder+"/") || !strings.Contains(strings.ToLower(f.Path), query) {
			continue
		}
		found = append(found, file{ID: f.ID, Path: f.Path, Size: f.Size, AddedAt: f.CreatedAt, Missing: f.MissingAt != nil,
			Shares: f.Shares, Downloads: f.Downloads, SHA256: f.SHA256})
	}
	out := filesOut{Total: len(found)}
	out.Files, out.Next = page(found, in.Skip)
	return out, nil
}

type sharesIn struct {
	State string `json:"state,omitempty" jsonschema:"active (not ended), ended or all; active when left out"`
	Skip  int    `json:"skip,omitempty" jsonschema:"the last answer's next, for the page after"`
}

type share struct {
	ID              string            `json:"id" jsonschema:"for the other tools: it isn't part of the link"`
	Name            string            `json:"name" jsonschema:"what the recipient sees"`
	State           domain.ShareState `json:"state" jsonschema:"active, ended, missing (a file is gone from the disk) or locked (too many wrong passwords)"`
	EndReason       domain.EndReason  `json:"endReason,omitempty" jsonschema:"limit, expired, revoked or file_deleted"`
	Yours           bool              `json:"yours" jsonschema:"made by the person you act for; someone else's only an admin changes"`
	Password        bool              `json:"password" jsonschema:"whether it asks for one"`
	Downloads       int               `json:"downloads"`
	MaxDownloads    *int              `json:"maxDownloads,omitempty" jsonschema:"left out for unlimited"`
	CreatedAt       time.Time         `json:"createdAt"`
	ExpiresAt       time.Time         `json:"expiresAt"`
	DeleteFileOnEnd bool              `json:"deleteFileOnEnd" jsonschema:"its files are deleted when it ends by itself"`
	Files           []string          `json:"files" jsonschema:"the paths of its files, the first 20"`
	FileCount       int               `json:"fileCount"`
}

func (t *tools) shareOf(sh domain.Share, me domain.User) share {
	now := t.Shares.Now()
	out := share{ID: shares.Ref(sh.ID), Name: sh.Name(), State: sh.State(now), EndReason: sh.Reason(now), Yours: sh.CreatedBy == me.ID,
		Password: sh.PasswordHash != "", Downloads: sh.Downloads, MaxDownloads: sh.MaxDownloads, CreatedAt: sh.CreatedAt,
		ExpiresAt: sh.ExpiresAt, DeleteFileOnEnd: sh.DeleteFileOnEnd, Files: []string{}, FileCount: len(sh.Files)}
	for _, f := range sh.Files[:min(len(sh.Files), maxPaths)] {
		out.Files = append(out.Files, f.Path)
	}
	return out
}

type sharesOut struct {
	Shares []share `json:"shares"`
	Total  int     `json:"total" jsonschema:"how many match, on every page"`
	Next   int     `json:"next,omitempty" jsonschema:"skip for the next page; left out on the last"`
}

func (t *tools) listShares(ctx context.Context, me domain.User, in sharesIn) (sharesOut, error) {
	filter := shares.Filter(in.State)
	switch filter {
	case "":
		filter = shares.FilterActive
	case shares.FilterActive, shares.FilterEnded, shares.FilterAll:
	default:
		return sharesOut{}, inputError("state is active, ended or all")
	}
	list, err := t.Shares.List(ctx, filter)
	if err != nil {
		return sharesOut{}, err
	}
	out := sharesOut{Shares: []share{}, Total: len(list)}
	list, out.Next = page(list, in.Skip)
	for _, sh := range list {
		out.Shares = append(out.Shares, t.shareOf(sh, me))
	}
	return out, nil
}

type activityIn struct {
	Before string `json:"before,omitempty" jsonschema:"the last answer's next, for the page after"`
}

// event is one of the log's without the recipient's address, nor the share's id, which is its link.
type event struct {
	At     time.Time        `json:"at"`
	Kind   domain.EventKind `json:"kind"`
	Share  string           `json:"shareId,omitempty"`
	Name   string           `json:"shareName,omitempty"`
	FileID string           `json:"fileId,omitempty"`
	Path   string           `json:"filePath,omitempty"`
	Detail string           `json:"detail,omitempty" jsonschema:"the file's path, why a share ended, or who changed it or saw its password"`
}

type activityOut struct {
	Events []event `json:"events"`
	Next   string  `json:"next,omitempty" jsonschema:"before for the next page; left out when there is none"`
}

func (t *tools) listActivity(ctx context.Context, _ domain.User, in activityIn) (activityOut, error) {
	list, err := t.Shares.Activity(ctx, in.Before)
	if err != nil {
		return activityOut{}, err
	}
	out := activityOut{Events: []event{}}
	for _, e := range list {
		out.Events = append(out.Events, event{At: e.At, Kind: e.Kind, Share: shares.Ref(e.ShareID), Name: e.ShareName, FileID: e.FileID,
			Path: e.FilePath, Detail: e.Detail})
		out.Next = e.ID
	}
	return out, nil
}
