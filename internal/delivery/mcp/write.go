package mcp

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

func (t *tools) addWrites(srv *mcp.Server) {
	yes, no := true, false
	writes := func(name, title, description string, a mcp.ToolAnnotations) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description, Annotations: &a}
	}
	add(t, srv, writes("create_share", "Make a share",
		"Makes a link to files of the library, one download for 7 days unless told otherwise. It answers the link; kipitshare makes the "+
			"password and shows it to the person alone, on the page passwordAt: tell them to get it there and send it to the recipient. "+
			"The files stay when the share ends.", mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &yes}), t.createShare)
	add(t, srv, writes("update_share", "Change a share",
		"Changes the name, the downloads or the end of a share with a password that hasn't ended; what is left out stays. "+
			"The person changes its password in kipitshare.", mcp.ToolAnnotations{DestructiveHint: &no, IdempotentHint: true, OpenWorldHint: &yes}), t.updateShare)
	add(t, srv, writes("end_share", "End a share",
		"Stops a share's link for good. Its files stay, even if the share was to delete them.",
		mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &yes}), t.endShare)
}

const day = 24 * 60 * 60

// days is n days in seconds, n within a year.
func days(n int) (int64, error) {
	if n < 1 || n > 365 {
		return 0, inputError("days is 1 to 365")
	}
	return int64(n) * day, nil
}

type createIn struct {
	FileIDs      []string `json:"fileIds,omitempty" jsonschema:"ids of list_files, in the order the recipient sees them; give these or folder"`
	Folder       string   `json:"folder,omitempty" jsonschema:"every file now under this folder of the library, in place of fileIds"`
	Name         string   `json:"name,omitempty" jsonschema:"what the recipient sees; the file's or the folder's name when left out"`
	MaxDownloads *int     `json:"maxDownloads,omitempty" jsonschema:"1 when left out"`
	Days         *int     `json:"days,omitempty" jsonschema:"how long it lasts, 1 to 365; 7 when left out"`
}

type createOut struct {
	share
	Link       string `json:"link"`
	PasswordAt string `json:"passwordAt" jsonschema:"the page of kipitshare where the person finds the password"`
}

func (t *tools) createShare(ctx context.Context, me domain.User, in createIn) (createOut, error) {
	limit, n := 1, 7
	if in.MaxDownloads != nil {
		limit = *in.MaxDownloads
	}
	if in.Days != nil {
		n = *in.Days
	}
	life, err := days(n)
	if err != nil {
		return createOut{}, err
	}
	if (len(in.FileIDs) == 0) == (in.Folder == "") {
		return createOut{}, inputError("give fileIds or folder")
	}
	sh, err := t.Shares.AgentCreate(ctx, me.ID, shares.New{FileIDs: in.FileIDs, Folder: in.Folder, DisplayName: in.Name,
		MaxDownloads: &limit, ExpiresIn: &life})
	if err != nil {
		return createOut{}, err
	}
	return createOut{share: t.shareOf(sh, me), Link: t.Shares.URL(sh.ID), PasswordAt: t.appURL + "/shares"}, nil
}

type updateIn struct {
	ID           string  `json:"id" jsonschema:"one of list_shares'"`
	Name         *string `json:"name,omitempty" jsonschema:"what the recipient sees; empty for the file's or the folder's name"`
	MaxDownloads *int    `json:"maxDownloads,omitempty" jsonschema:"in all, those done included: at or under them, the share ends"`
	Days         *int    `json:"days,omitempty" jsonschema:"it ends this many days from now, 1 to 365"`
}

func (t *tools) updateShare(ctx context.Context, me domain.User, in updateIn) (share, error) {
	var end *time.Time
	if in.Days != nil {
		life, err := days(*in.Days)
		if err != nil {
			return share{}, err
		}
		at := t.Shares.Now().Add(time.Duration(life) * time.Second)
		end = &at
	}
	sh, err := t.Shares.AgentEdit(ctx, in.ID, me.ID, in.Name, shares.Maybe[int]{Set: in.MaxDownloads != nil, Value: in.MaxDownloads}, end)
	if err != nil {
		return share{}, err
	}
	return t.shareOf(sh, me), nil
}

type endIn struct {
	ID string `json:"id" jsonschema:"one of list_shares'"`
}

func (t *tools) endShare(ctx context.Context, me domain.User, in endIn) (share, error) {
	sh, err := t.Shares.AgentEnd(ctx, in.ID, me.ID)
	if err != nil {
		return share{}, err
	}
	return t.shareOf(sh, me), nil
}
