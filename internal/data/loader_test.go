package data

import (
	"testing"
	"testing/fstest"
)

const sampleCISSPJSON = `{
  "id": "cissp",
  "name": "CISSP",
  "full_name": "Certified Information Systems Security Professional",
  "tagline": "Security leadership",
  "outline_effective": "April 15, 2024",
  "official_sources": ["https://www.isc2.org"],
  "exam_info": {
    "format": "CAT",
    "min_questions": 100,
    "max_questions": 150,
    "pretest_items": 25,
    "duration_minutes": 180,
    "passing_score": 700,
    "max_score": 1000,
    "experience_requirement": "5 years"
  },
  "code_of_ethics": ["Protect society."],
  "exam_mindset": ["Think like a risk advisor."],
  "domains": [
    {
      "id": 1,
      "code": "D1",
      "name": "Security and Risk Management",
      "weight_percent": 100,
      "gist": "Governance first.",
      "key_concepts": [{"term": "ALE", "gist": "SLE * ARO", "exam_tip": "Compute SLE first", "official_ref": "1.5"}],
      "official_objectives": ["1.1 Understand ethics"],
      "pitfalls": ["Fixing technically before checking policy"]
    }
  ],
  "questions": [
    {
      "id": "cissp-d1-001",
      "domain_id": 1,
      "objective_ref": "1.1",
      "difficulty": 3,
      "scenario_type": "decision",
      "stem": "What comes first in the ISC2 Code of Ethics?",
      "options": ["Protect society", "Serve principals", "Advance profession", "Follow contract"],
      "correct": 0,
      "hint": "Check canon priority.",
      "gist": "Public safety and society come first.",
      "mindset": "Ethics canons are strictly ordered.",
      "explanation": "Canon 1 is Protect society, the common good, necessary public trust and confidence, and the infrastructure.",
      "option_rationales": ["Correct: Canon 1.", "Canon 3.", "Canon 4.", "Not a canon."],
      "source_ref": "ISC2 Code of Ethics",
      "tags": ["ethics"]
    }
  ]
}`

const sampleCCSPJSON = `{
  "id": "ccsp",
  "name": "CCSP",
  "full_name": "Certified Cloud Security Professional",
  "tagline": "Cloud security",
  "outline_effective": "August 1, 2026",
  "official_sources": ["https://www.isc2.org"],
  "exam_info": {
    "format": "CAT",
    "min_questions": 100,
    "max_questions": 150,
    "pretest_items": 25,
    "duration_minutes": 180,
    "passing_score": 700,
    "max_score": 1000,
    "experience_requirement": "5 years"
  },
  "code_of_ethics": ["Protect society."],
  "exam_mindset": ["Shared responsibility."],
  "domains": [
    {
      "id": 1,
      "code": "D1",
      "name": "Cloud Concepts, Architecture and Design",
      "weight_percent": 100,
      "gist": "Cloud fundamentals.",
      "key_concepts": [],
      "official_objectives": ["1.1 Cloud concepts"],
      "pitfalls": []
    }
  ],
  "questions": [
    {
      "id": "ccsp-d1-001",
      "domain_id": 1,
      "objective_ref": "1.1",
      "difficulty": 2,
      "scenario_type": "concept",
      "stem": "Who retains ultimate accountability for cloud customer data?",
      "options": ["Cloud customer", "Cloud provider", "Broker", "Auditor"],
      "correct": 0,
      "hint": "Accountability cannot be outsourced.",
      "gist": "You can outsource responsibility, never accountability.",
      "mindset": "Governance stays with the customer.",
      "explanation": "Under the Shared Responsibility Model, the cloud customer remains accountable for data protection and compliance.",
      "option_rationales": ["Correct.", "Wrong.", "Wrong.", "Wrong."],
      "source_ref": "ISC2 CCSP 1.1",
      "tags": ["shared-responsibility"]
    }
  ]
}`

func TestLoadFromFSAndCanonicalOrder(t *testing.T) {
	fsys := fstest.MapFS{
		"ccsp.json":  {Data: []byte(sampleCCSPJSON)},
		"cissp.json": {Data: []byte(sampleCISSPJSON)},
		"README.txt": {Data: []byte("ignored non-json")},
	}

	reg, err := LoadFromFS(fsys)
	if err != nil {
		t.Fatalf("LoadFromFS failed: %v", err)
	}
	all := reg.All()
	if len(all) != 2 {
		t.Fatalf("got %d exams, want 2", len(all))
	}
	// Canonical order puts CISSP before CCSP even though ccsp.json sorts alphabetically first.
	if all[0].ID != "cissp" || all[1].ID != "ccsp" {
		t.Fatalf("unexpected canonical order: %s, %s", all[0].ID, all[1].ID)
	}

	ex, ok := reg.Get("CISSP")
	if !ok || ex.Name != "CISSP" {
		t.Fatalf("case-insensitive lookup failed: ok=%v", ok)
	}

	if !IsCSSPTypo("cssp") || !IsCSSPTypo("CSSP") || IsCSSPTypo("ccsp") {
		t.Fatalf("IsCSSPTypo behaved unexpectedly")
	}
}

func TestLoadFromFSRejectsInvalidJSON(t *testing.T) {
	fsys := fstest.MapFS{
		"broken.json": {Data: []byte(`{"id": "broken"`)},
	}
	if _, err := LoadFromFS(fsys); err == nil {
		t.Fatalf("expected error on invalid JSON")
	}
}

func TestLoadEmbeddedAllFourExams(t *testing.T) {
	reg, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded failed: %v", err)
	}
	wantOrder := []string{"cissp", "ccsp", "csslp", "sscp"}
	gotIDs := reg.IDs()
	if len(gotIDs) != len(wantOrder) {
		t.Fatalf("got embedded exams %v, want %v", gotIDs, wantOrder)
	}
	for i, id := range wantOrder {
		if gotIDs[i] != id {
			t.Fatalf("exam[%d] = %q, want %q", i, gotIDs[i], id)
		}
	}

	wantDomains := map[string]int{"cissp": 8, "ccsp": 6, "csslp": 8, "sscp": 7}
	minQuestions := map[string]int{"cissp": 48, "ccsp": 42, "csslp": 40, "sscp": 35}
	for _, ex := range reg.All() {
		if len(ex.Domains) != wantDomains[ex.ID] {
			t.Errorf("%s has %d domains, want %d", ex.ID, len(ex.Domains), wantDomains[ex.ID])
		}
		if len(ex.Questions) < minQuestions[ex.ID] {
			t.Errorf("%s has %d questions, want >= %d", ex.ID, len(ex.Questions), minQuestions[ex.ID])
		}
		if len(ex.CodeOfEthics) != 4 {
			t.Errorf("%s has %d Code of Ethics canons, want 4", ex.ID, len(ex.CodeOfEthics))
		}
	}
}
