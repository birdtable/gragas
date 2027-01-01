package proof_test

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
)

// digestOf is the digest a test writes as @x: x, 64 times.
func digestOf(x string) string { return "sha256:" + strings.Repeat(x, 64) }

// side is one judge with the good side of its pair: the items it reads, one a line.
type side struct {
	judge string
	facts proof.RecordFacts
	good  []string
	// written is the files of the run beside its record, nil where the judge reads none.
	written map[string]string
}

func schemaGood() side {
	facts := proof.RecordFacts{
		Migrations: []proof.RecordedFile{{Path: "db/0001.sql", Digest: digestOf("1")}, {Path: "db/0002.sql", Digest: digestOf("2")}},
		Queries:    map[string]string{},
	}
	good := []string{
		`{"item":"empty","tables":0}`,
		`{"item":"migration","path":"db/0001.sql","file":@1}`,
		`{"item":"migration","path":"db/0002.sql","file":@2}`,
		`{"item":"replayed","tables":2}`,
	}
	for _, q := range []string{
		"names", "checks", "mandatory-columns", "primary-keys", "references", "audit-columns", "one-of-several-kinds",
	} {
		facts.Queries[q] = digestOf("3")
		good = append(good, `{"item":"query","query":"`+q+`","file":@3,"rows":0,"planted":1}`)
	}
	return side{"schema", facts, good, nil}
}

func goodStores() []side {
	return []side{
		{judge: "atomic-write", facts: proof.RecordFacts{}, good: []string{
			`{"item":"contents","old":@a,"new":@b}`,
			`{"item":"crash","after":"temp-created","target":@a}`,
			`{"item":"crash","after":"file-flushed","target":@a}`,
			`{"item":"crash","after":"renamed","target":@b}`,
			`{"item":"crash","after":"folder-flushed","target":@b}`,
			`{"item":"failure","made":1,"target":@a,"temps":0}`,
			`{"item":"race","writers":8,"names":8}`,
		}},
		{judge: "open-place", facts: proof.RecordFacts{}, good: []string{
			`{"item":"open","needs":"log","on":"local","plain":true,"outcome":"opened"}`,
			`{"item":"open","needs":"log","on":"fuse","plain":true,"outcome":"refused"}`,
		}},
		{judge: "compare-write", facts: proof.RecordFacts{}, good: []string{
			`{"item":"seeded","mutation":"rename","state":@a}`,
			`{"item":"fresh","mutation":"rename","outcome":"applied","state":@b}`,
			`{"item":"stale","mutation":"rename","outcome":"conflict","would":@c,"state":@b}`,
			`{"item":"missing","mutation":"rename","outcome":"not-found"}`,
		}},
		{judge: "crash-restart", facts: proof.RecordFacts{Workload: &proof.RecordedFile{Path: "test/load.txt", Digest: digestOf("4")}}, good: []string{
			`{"item":"workload","path":"test/load.txt","file":@4,"operations":12}`,
			`{"item":"kill","at":3,"restarted":true,"asserted":4,"broken":0}`,
			`{"item":"kill","at":9,"restarted":true,"asserted":4,"broken":0}`,
			`{"item":"planted-fault","broken":1}`,
		}},
		{judge: "restore", facts: proof.RecordFacts{Minimums: map[string]int64{"parcels": 100}}, good: []string{
			`{"item":"source","store":"parcels","minimum":100,"before":120,"after":120}`,
			`{"item":"restored","store":"parcels","rows":120,"integrity":"ok"}`,
		}},
	}
}

func goodDatabases() []side {
	return []side{
		schemaGood(),
		{judge: "migration-lock", facts: proof.RecordFacts{}, good: []string{
			`{"item":"session","lock_timeout":4000,"statement_timeout":60000}`,
			`{"item":"blocked","held":true,"outcome":"lock-timeout"}`,
			`{"item":"retried","outcome":"applied"}`,
		}},
		{judge: "store-port", facts: proof.RecordFacts{Floors: map[string]int64{"engine-a": 40200}}, good: []string{
			`{"item":"engine","engine":"engine-a","version":40200,"floor":40200}`,
			`{"item":"writers","sessions":8,"wrote":400,"found":400}`,
			`{"item":"retry","conflicts":1,"landed":true}`,
			`{"item":"order","want":@a,"got":@a}`,
			`{"item":"time","want":@b,"got":@b}`,
			`{"item":"width","want":"9223372036854775807","got":"9223372036854775807"}`,
		}},
	}
}

func goodPrograms() []side {
	selection := proof.RecordFacts{Changed: []string{"a.go"}}
	return []side{
		{judge: "origin-writes", facts: proof.RecordFacts{}, good: []string{
			`{"item":"probe","from":"own","method":"POST","route":"/x","status":204}`,
			`{"item":"probe","from":"same-site","method":"POST","route":"/x","status":403}`,
			`{"item":"probe","from":"other","method":"POST","route":"/x","status":403}`,
			`{"item":"probe","from":"other","method":"GET","route":"/x","status":200}`,
		}},
		{judge: "twice-delivered", facts: proof.RecordFacts{}, good: []string{
			`{"item":"before","state":@a}`,
			`{"item":"first","state":@b,"message":"m","taken":1}`,
			`{"item":"second","state":@b,"message":"m","taken":2}`,
		}},
		{judge: "selection", facts: selection, good: []string{
			`{"item":"selection","changed":["a.go"],"unplaced":[],"chosen":["t1"],"all":["t1","t2"],"reasons":[]}`,
			`{"item":"planted","changed":["a.go","zz"],"unplaced":["zz"],"chosen":["t2","t1"],"all":["t1","t2"],"reasons":["zz"]}`,
		}},
	}
}

func everyGood() []side {
	return slices.Concat(goodStores(), goodDatabases(), goodPrograms(), goodBrowser(), goodBrowserMore(), goodSelect(), goodContract(), goodMusts(), goodDaemon(), goodService(), goodEngines(), goodShown(), goodPlanted(), goodLive(), goodChanged(), goodMeasured(), goodCorpus(), goodOwn(), goodBound(), goodWords(), goodPages())
}
