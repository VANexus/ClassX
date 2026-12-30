package conformance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type itfDoc struct {
	States []map[string]json.RawMessage `json:"states"`
}

func loadITF(t *testing.T, prefix string) []itfDoc {
	t.Helper()
	dir := filepath.Join("..", "..", "specs", "itf")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read specs/itf: %v (run scripts/verify-formal.sh first)", err)
	}
	var docs []itfDoc
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix+"_") && strings.HasSuffix(e.Name(), ".itf.json") {
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			var d itfDoc
			if err := json.Unmarshal(raw, &d); err != nil {
				t.Fatalf("decode %s: %v", e.Name(), err)
			}
			docs = append(docs, d)
		}
	}
	if len(docs) == 0 {
		t.Fatalf("no ITF traces found for prefix %q", prefix)
	}
	return docs
}

func itfTag(raw json.RawMessage) string {
	var v struct {
		Tag string `json:"tag"`
	}
	_ = json.Unmarshal(raw, &v)
	return v.Tag
}

func itfBool(raw json.RawMessage) bool {
	var b bool
	_ = json.Unmarshal(raw, &b)
	return b
}

func itfInt(raw json.RawMessage) int64 {
	var obj struct {
		BigInt string `json:"#bigint"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.BigInt != "" {
		var n int64
		for _, ch := range obj.BigInt {
			if ch >= '0' && ch <= '9' {
				n = n*10 + int64(ch-'0')
			}
		}
		if strings.HasPrefix(obj.BigInt, "-") {
			n = -n
		}
		return n
	}
	var n int64
	_ = json.Unmarshal(raw, &n)
	return n
}

func itfStr(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func itfMapEntries(raw json.RawMessage) [][2]json.RawMessage {
	var m struct {
		Entries [][2]json.RawMessage `json:"#map"`
	}
	_ = json.Unmarshal(raw, &m)
	return m.Entries
}

func TestJobLifecycleITFConformance(t *testing.T) {
	docs := loadITF(t, "job_lifecycle")
	for ti, doc := range docs {
		for si, st := range doc.States {
			globalRound := itfInt(st["globalRound"])
			globalFireAt := itfInt(st["globalFireAt"])
			controlAlive := itfBool(st["controlAlive"])
			lastAction := itfStr(st["lastAction"])
			for _, pair := range itfMapEntries(st["jobs"]) {
				id := itfStr(pair[0])
				var j map[string]json.RawMessage
				_ = json.Unmarshal(pair[1], &j)
				status := itfTag(j["status"])
				dispatched := itfBool(j["dispatched"])
				deleted := itfBool(j["deleted"])
				filled := itfInt(j["filledGroups"])
				pending := itfInt(j["pendingTargets"])
				attempts := itfInt(j["attemptCount"])
				engineActive := itfBool(j["engineActive"])
				uncertain := itfBool(j["uncertainOutcome"])
				reconciled := itfBool(j["reconciled"])
				personal := itfBool(j["personal"])
				mode := itfTag(j["mode"])

				if deleted && (dispatched || attempts > 0 || engineActive) {
					t.Fatalf("trace %d state %d job %s: deleted active/dispatched job", ti, si, id)
				}
				if (status == "Draft" || status == "Armed" || status == "RunningPreflight") && dispatched {
					t.Fatalf("trace %d state %d job %s: pre-dispatch status with dispatched=true", ti, si, id)
				}
				if filled > 0 && (status == "Failed" || status == "Cancelled") {
					t.Fatalf("trace %d state %d job %s: partial fill masked by %s", ti, si, id, status)
				}
				if controlAlive && lastAction == "recover" && status == "RunningPreflight" {
					t.Fatalf("trace %d state %d job %s: orphan RunningPreflight after recovery", ti, si, id)
				}
				if (status == "Succeeded" || status == "Partial" || status == "Reconciling") && pending != 0 {
					t.Fatalf("trace %d state %d job %s: unsettled pending targets (%d) in %s", ti, si, id, pending, status)
				}
				if (status == "Succeeded" || status == "Partial") && uncertain && !reconciled {
					t.Fatalf("trace %d state %d job %s: uncertain outcome not reconciled", ti, si, id)
				}
				if !deleted && !personal && mode == "Scheduled" && status == "Armed" {
					if itfInt(j["round"]) != globalRound || itfInt(j["fireAt"]) != globalFireAt {
						t.Fatalf("trace %d state %d job %s: armed global job out of sync with global settings", ti, si, id)
					}
				}
			}
		}
	}
}

func TestRoundClockSessionITFConformance(t *testing.T) {
	docs := loadITF(t, "round_clock_session")
	for ti, doc := range docs {
		for si, st := range doc.States {
			if itfBool(st["timedFired"]) {
				if itfTag(st["calState"]) != "Valid" {
					t.Fatalf("trace %d state %d: timed fire without Valid calibration", ti, si)
				}
				if itfInt(st["firedAtCampus"]) < itfInt(st["targetCampus"]) {
					t.Fatalf("trace %d state %d: early fire before campus target", ti, si)
				}
			}
			if itfBool(st["budgetTimerStarted"]) {
				for _, pair := range itfMapEntries(st["prio1"]) {
					if itfTag(pair[1]) == "Pending" {
						t.Fatalf("trace %d state %d: budget timer started while prio1 %s pending", ti, si, itfStr(pair[0]))
					}
				}
			}
			if itfBool(st["callerACancelled"]) && itfTag(st["sfState"]) == "SfRunning" && itfTag(st["callerBResult"]) != "Pending" {
				t.Fatalf("trace %d state %d: caller A cancel affected caller B", ti, si)
			}
		}
	}
}

func TestAuthTenantITFConformance(t *testing.T) {
	docs := loadITF(t, "auth_tenant")
	for ti, doc := range docs {
		for si, st := range doc.States {
			for _, pair := range itfMapEntries(st["users"]) {
				u := itfStr(pair[0])
				var rec map[string]json.RawMessage
				_ = json.Unmarshal(pair[1], &rec)
				if itfBool(rec["enrolled"]) && itfStr(rec["boundStudentNo"]) != u {
					t.Fatalf("trace %d state %d: boundStudentNo mismatch for %s", ti, si, u)
				}
				if itfStr(rec["role"]) == "admin" && u != "admin" {
					t.Fatalf("trace %d state %d: privilege escalation for %s", ti, si, u)
				}
				if itfBool(rec["disabled"]) {
					if itfInt(rec["activeSessions"]) != 0 || itfInt(rec["activeSse"]) != 0 || itfInt(rec["activeJobs"]) != 0 {
						t.Fatalf("trace %d state %d: disabled user %s retains active surface", ti, si, u)
					}
				}
			}
			var used struct {
				Set []json.RawMessage `json:"#set"`
			}
			_ = json.Unmarshal(st["inviteUsedBy"], &used)
			if itfInt(st["inviteRemaining"])+int64(len(used.Set)) != 1 {
				t.Fatalf("trace %d state %d: invite conservation violated", ti, si)
			}
			var probes struct {
				Set []json.RawMessage `json:"#set"`
			}
			_ = json.Unmarshal(st["roundProbeUsers"], &probes)
			for _, p := range probes.Set {
				if itfStr(p) != "admin" {
					t.Fatalf("trace %d state %d: non-admin %s used for global round probe", ti, si, itfStr(p))
				}
			}
		}
	}
}

func TestBackendRacesITFConformance(t *testing.T) {
	docs := loadITF(t, "backend_races")
	for ti, doc := range docs {
		for si, st := range doc.States {
			disabled := itfBool(st["userDisabled"])
			if disabled && itfBool(st["preflightRunning"]) {
				t.Fatalf("trace %d state %d: kicked user retains live preflight", ti, si)
			}
			if disabled && itfInt(st["filledGroups"]) > 0 && itfStr(st["jobStatus"]) == "cancelled" {
				t.Fatalf("trace %d state %d: kicked user partial fill masked by cancelled", ti, si)
			}
			if disabled && (itfBool(st["sessionActive"]) || itfBool(st["zombieHeartbeatAllowed"])) {
				t.Fatalf("trace %d state %d: kicked user retains zombie session", ti, si)
			}
			if itfBool(st["r2CancelledByR1"]) || itfBool(st["r2BlockedByFinishedR1"]) {
				t.Fatalf("trace %d state %d: run1 poisoned or blocked run2", ti, si)
			}
			if itfInt(st["mongoObsCount"]) > 1 {
				t.Fatalf("trace %d state %d: duplicate mongo observation inserted", ti, si)
			}
			if itfBool(st["concurrentScheduleUpdated"]) && itfInt(st["globalFireAt"]) != 200 {
				t.Fatalf("trace %d state %d: catalog sync clobbered globalFireAt", ti, si)
			}
		}
	}
}

func TestReputationCurriculumITFConformance(t *testing.T) {
	docs := loadITF(t, "reputation_curriculum")
	for ti, doc := range docs {
		for si, st := range doc.States {
			if !itfBool(st["encryptedAtRest"]) {
				t.Fatalf("trace %d state %d: entry not encrypted at rest", ti, si)
			}
			if itfBool(st["plaintextLeaked"]) {
				t.Fatalf("trace %d state %d: plaintext leaked to disk/log", ti, si)
			}
			if itfBool(st["manualOverwriteViolation"]) {
				t.Fatalf("trace %d state %d: manual edit overwritten without opt-in", ti, si)
			}
			if itfBool(st["staleTokenApplied"]) {
				t.Fatalf("trace %d state %d: stale/used preview token applied", ti, si)
			}
			if itfBool(st["hiddenLeakOccurred"]) {
				t.Fatalf("trace %d state %d: hidden/deleted entry leaked to student", ti, si)
			}
			if itfBool(st["cooldownBypassViolation"]) {
				t.Fatalf("trace %d state %d: curriculum cooldown bypassed", ti, si)
			}
			if itfBool(st["cacheMissViolation"]) {
				t.Fatalf("trace %d state %d: fresh cache triggered JWXT fetch", ti, si)
			}
			if itfBool(st["dupSnapshotViolation"]) {
				t.Fatalf("trace %d state %d: duplicate progress snapshot appended", ti, si)
			}
			if itfInt(st["snapshotCount"]) > itfInt(st["jwxtFetchCount"]) {
				t.Fatalf("trace %d state %d: snapshots exceed fetches", ti, si)
			}
		}
	}
}

func TestAdminOpsITFConformance(t *testing.T) {
	docs := loadITF(t, "admin_ops")
	for ti, doc := range docs {
		var prevAudit int64
		for si, st := range doc.States {
			if itfStr(st["role0"]) != "admin" || itfBool(st["dis0"]) {
				t.Fatalf("trace %d state %d: bootstrap admin u0 harmed", ti, si)
			}
			activeAdmins := 0
			for _, pair := range [][2]string{{"role0", "dis0"}, {"role1", "dis1"}, {"role2", "dis2"}} {
				if itfStr(st[pair[0]]) == "admin" && !itfBool(st[pair[1]]) {
					activeAdmins++
				}
			}
			if activeAdmins < 1 {
				t.Fatalf("trace %d state %d: active admin count dropped below 1", ti, si)
			}
			audit := itfInt(st["auditCount"])
			if audit < prevAudit {
				t.Fatalf("trace %d state %d: auditCount decreased from %d to %d", ti, si, prevAudit, audit)
			}
			prevAudit = audit
			for _, flag := range []string{
				"bootstrapHarmViolation",
				"lastAdminViolation",
				"selfHarmViolation",
				"pausedClaimViolation",
				"maintenanceWriteViolation",
				"auditSkipViolation",
			} {
				if itfBool(st[flag]) {
					t.Fatalf("trace %d state %d: violation flag %s triggered", ti, si, flag)
				}
			}
		}
	}
}
