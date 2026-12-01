package feed

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A Rule picks items of a feed to add by themselves: those whose titles
// match Include and not Exclude, both regular expressions that ignore case.
type Rule struct {
	Include string `json:"include"`
	Exclude string `json:"exclude,omitempty"`
	Dir     string `json:"dir,omitempty"` // where to save; "" for the default folder
}

type compiledRule struct {
	Rule

	inc, exc *regexp.Regexp
}

func (r *compiledRule) matches(title string) bool {
	return r.inc != nil && r.inc.MatchString(title) && (r.exc == nil || !r.exc.MatchString(title))
}

func compilePattern(what, s string) (*regexp.Regexp, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}

	re, err := regexp.Compile("(?i)" + s)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}

	return re, nil
}

// compileRule checks r and readies it for matching.
func compileRule(r Rule) (*compiledRule, error) {
	r.Include = strings.TrimSpace(r.Include)
	r.Exclude = strings.TrimSpace(r.Exclude)
	r.Dir = strings.TrimSpace(r.Dir)

	if r.Include == "" {
		return nil, errors.New("a rule needs something to include")
	}

	inc, err := compilePattern("include", r.Include)
	if err != nil {
		return nil, err
	}

	exc, err := compilePattern("exclude", r.Exclude)
	if err != nil {
		return nil, err
	}

	return &compiledRule{
		Rule: r,
		inc:  inc,
		exc:  exc,
	}, nil
}

// CheckRule reports what is wrong with r, if anything.
func CheckRule(r Rule) error {
	_, err := compileRule(r)
	return err
}

// match is the first rule of f that takes title, or nil.
func (f *feedState) match(title string) *compiledRule {
	for _, r := range f.rules {
		if r.matches(title) {
			return r
		}
	}

	return nil
}

// AddRule gives the feed at u a new rule. The items in the feed now that it
// matches are added at once, and those that appear later as they do.
func (m *Manager) AddRule(u string, r Rule) error {
	cr, err := compileRule(r)
	if err != nil {
		return err
	}

	return m.changeRules(u, cr, func(f *feedState) error {
		f.rules = append(f.rules, cr)
		return nil
	})
}

// SetRule replaces rule i of the feed at u, and adds the items in the feed
// that the new rule matches.
func (m *Manager) SetRule(u string, i int, r Rule) error {
	cr, err := compileRule(r)
	if err != nil {
		return err
	}

	return m.changeRules(u, cr, func(f *feedState) error {
		if i < 0 || i >= len(f.rules) {
			return fmt.Errorf("no rule %d", i+1)
		}

		f.rules[i] = cr

		return nil
	})
}

// RemoveRule drops rule i of the feed at u. Torrents it added stay.
func (m *Manager) RemoveRule(u string, i int) error {
	return m.changeRules(u, nil, func(f *feedState) error {
		if i < 0 || i >= len(f.rules) {
			return fmt.Errorf("no rule %d", i+1)
		}

		f.rules = slices.Delete(f.rules, i, i+1)

		return nil
	})
}

// changeRules applies change to the feed at u, then adds the items rule
// takes: now, when the feed has been fetched, or else after its fetch.
func (m *Manager) changeRules(u string, rule *compiledRule, change func(*feedState) error) error {
	m.mu.Lock()

	f := m.find(u)
	if f == nil {
		m.mu.Unlock()
		return fmt.Errorf("not following %s", u)
	}

	err := change(f)
	if err != nil {
		m.mu.Unlock()
		return err
	}

	f.syncRules()

	var jobs []job

	if rule != nil {
		if f.fetched {
			jobs = f.jobsFor(rule, false)
		} else {
			f.pending = append(f.pending, rule)
		}
	}

	m.saveLocked()
	m.startLocked(f, jobs)
	m.mu.Unlock()
	m.cfg.Changed()

	return nil
}

// syncRules copies the compiled rules into the Feed that is saved and shown.
func (f *feedState) syncRules() {
	f.Rules = make([]Rule, len(f.rules))

	for i, r := range f.rules {
		f.Rules[i] = r.Rule
	}
}

// A job is an item to add, and where to.
type job struct {
	item Item
	dir  string
	auto bool
}

// jobsFor is the items rule matches that are not added or being added.
// With fresh, only items not seen before count.
func (f *feedState) jobsFor(rule *compiledRule, fresh bool) []job {
	var out []job

	for _, it := range f.items {
		if f.added[it.ID] || f.adding[it.ID] || !rule.matches(it.Title) {
			continue
		}

		if fresh && slices.Contains(f.seen, it.ID) {
			continue
		}

		out = append(out, job{
			item: it,
			dir:  rule.Dir,
			auto: true,
		})
	}

	return out
}

// startLocked marks the jobs' items as being added and adds them, one at a
// time, in the background; m.mu is held.
func (m *Manager) startLocked(f *feedState, jobs []job) {
	if len(jobs) == 0 {
		return
	}

	for _, j := range jobs {
		f.adding[j.item.ID] = true
	}

	u := f.URL
	label := f.label()

	m.wg.Add(1)

	go func() {
		defer m.wg.Done()

		for _, j := range jobs {
			if m.ctx.Err() != nil {
				return
			}

			m.addItem(u, label, j)
		}
	}()
}
