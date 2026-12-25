package app

import (
	"time"

	"api-doc-mygo/internal/syncing"
)

// applySyncExample writes a response sample pulled from the server under the
// request its api_uid names. Headers and the local note are not in the sync
// payload; an existing file keeps them.
func (a *app) applySyncExample(col *collection, it syncing.Item, rep *syncReport) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	r := findRequestByUID(col, p.APIUID)
	if r == nil {
		rep.Skipped++
		return nil
	}
	ex := responseExample{
		UID: it.UID, Name: p.Name, Status: p.Status, ContentType: p.ContentType,
		Body: p.Sample, Seq: p.Seq, SavedAt: time.Now(),
	}
	if prev := findResponseExample(col, r, it.UID); prev != nil {
		ex.Headers, ex.Note, ex.SavedAt, ex.StatusText = prev.Headers, prev.Note, prev.SavedAt, prev.StatusText
	}
	if err := writeResponseExample(col, r, ex); err != nil {
		return err
	}
	a.refreshOpenExamples(r)
	rep.Applied++
	return nil
}

func (a *app) applySyncExampleDelete(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	_ = a.dropPendingDelete(col, it.UID)
	a.clearDeletedRecord(b, syncing.TypeExample, it.UID)
	for _, r := range allRequests(col) {
		if findResponseExample(col, r, it.UID) == nil {
			continue
		}
		if err := deleteResponseExample(col, r, it.UID); err != nil {
			return err
		}
		a.refreshOpenExamples(r)
		rep.Deleted++
		return nil
	}
	rep.Skipped++
	return nil
}

func (a *app) refreshOpenExamples(r *Request) {
	if r == nil {
		return
	}
	a.onMain(func() {
		examples := loadResponseExamples(a.currentCollection(), r)
		for _, tb := range a.tabs {
			if tb == nil || tb.Req == nil || tb.Req.UID != r.UID {
				continue
			}
			tb.Req.Examples = examples
			if tb.exampleUID != "" && findResponseExample(a.currentCollection(), r, tb.exampleUID) == nil {
				tb.resetResponseExampleMark()
				tb.touchResp()
			}
		}
	})
}
