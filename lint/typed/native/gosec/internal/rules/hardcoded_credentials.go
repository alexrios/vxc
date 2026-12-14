package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"sync"

	zxcvbn "github.com/versatile-sh/vxc/lint/internal/upstream/ccojocar/zxcvbn-go"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

type secretPattern struct {
	name   string
	regexp *regexp.Regexp
}

type entropyCacheKey string

type secretPatternCacheKey string

var secretsPatterns = sync.OnceValue(func() []secretPattern {
	return []secretPattern{
		{
			name:   "RSA private key",
			regexp: regexp.MustCompile(`-----BEGIN RSA PRIVATE KEY-----`),
		},
		{
			name:   "SSH (DSA) private key",
			regexp: regexp.MustCompile(`-----BEGIN DSA PRIVATE KEY-----`),
		},
		{
			name:   "SSH (EC) private key",
			regexp: regexp.MustCompile(`-----BEGIN EC PRIVATE KEY-----`),
		},
		{
			name:   "PGP private key block",
			regexp: regexp.MustCompile(`-----BEGIN PGP PRIVATE KEY BLOCK-----`),
		},
		{
			name:   "Slack Token",
			regexp: regexp.MustCompile(`xox[pborsa]-[0-9]{12}-[0-9]{12}-[0-9]{12}-[a-z0-9]{32}`),
		},
		{
			name:   "AWS API Key",
			regexp: regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
		},
		{
			name:   "AWS Temporary Access Key",
			regexp: regexp.MustCompile(`ASIA[0-9A-Z]{16}`),
		},
		{
			name:   "Amazon MWS Auth Token",
			regexp: regexp.MustCompile(`amzn\.mws\.[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`),
		},
		{
			name:   "AWS AppSync GraphQL Key",
			regexp: regexp.MustCompile(`da2-[a-z0-9]{26}`),
		},
		{
			name:   "GitHub personal access token",
			regexp: regexp.MustCompile(`ghp_[a-zA-Z0-9]{36}`),
		},
		{
			name:   "GitHub fine-grained access token",
			regexp: regexp.MustCompile(`github_pat_[a-zA-Z0-9]{22}_[a-zA-Z0-9]{59}`),
		},
		{
			name:   "GitHub action temporary token",
			regexp: regexp.MustCompile(`ghs_[a-zA-Z0-9]{36}`),
		},
		{
			name:   "Google API Key",
			regexp: regexp.MustCompile(`AIza[0-9A-Za-z\-_]{35}`),
		},

		{
			name:   "Google Cloud Platform OAuth",
			regexp: regexp.MustCompile(`[0-9]+-[0-9A-Za-z_]{32}\.apps\.googleusercontent\.com`),
		},

		{
			name:   "Google (GCP) Service-account",
			regexp: regexp.MustCompile(`"type": "service_account"`),
		},

		{
			name:   "Google OAuth Access Token",
			regexp: regexp.MustCompile(`ya29\.[0-9A-Za-z\-_]+`),
		},

		{
			name:   "Generic API Key",
			regexp: regexp.MustCompile(`[aA][pP][iI]_?[kK][eE][yY].*[''|"][0-9a-zA-Z]{32,45}[''|"]`),
		},
		{
			name:   "Generic Secret",
			regexp: regexp.MustCompile(`[sS][eE][cC][rR][eE][tT].*[''|"][0-9a-zA-Z]{32,45}[''|"]`),
		},
		{
			name:   "Heroku API Key",
			regexp: regexp.MustCompile(`[hH][eE][rR][oO][kK][uU].*[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}`),
		},
		{
			name:   "MailChimp API Key",
			regexp: regexp.MustCompile(`[0-9a-f]{32}-us[0-9]{1,2}`),
		},
		{
			name:   "Mailgun API Key",
			regexp: regexp.MustCompile(`key-[0-9a-zA-Z]{32}`),
		},
		{
			name:   "Password in URL",
			regexp: regexp.MustCompile(`[a-zA-Z]{3,10}://[a-zA-Z0-9\.\-\_\+]{1,64}:[a-zA-Z0-9\.\-\_\!\$\%\&\*\+\=\^\(\)]{1,128}@[a-zA-Z0-9\.\-\_]+(:[0-9]+)?(/[^"'\s]*)?(["'\s]|$)`),
		},
		{
			name:   "Slack Webhook",
			regexp: regexp.MustCompile(`https://hooks\.slack\.com/services/T[a-zA-Z0-9_]{8}/B[a-zA-Z0-9_]{8}/[a-zA-Z0-9_]{24}`),
		},
		{
			name:   "Stripe API Key",
			regexp: regexp.MustCompile(`sk_live_[0-9a-zA-Z]{24}`),
		},
		{
			name:   "Stripe Restricted API Key",
			regexp: regexp.MustCompile(`rk_live_[0-9a-zA-Z]{24}`),
		},
		{
			name:   "Square Access Token",
			regexp: regexp.MustCompile(`sq0atp-[0-9A-Za-z\-_]{22}`),
		},
		{
			name:   "Square OAuth Secret",
			regexp: regexp.MustCompile(`sq0csp-[0-9A-Za-z\-_]{43}`),
		},
		{
			name:   "Telegram Bot API Key",
			regexp: regexp.MustCompile(`[0-9]+:AA[0-9A-Za-z\-_]{33}`),
		},
		{
			name:   "Twilio API Key",
			regexp: regexp.MustCompile(`SK[0-9a-fA-F]{32}`),
		},
		{
			name:   "Twitter Access Token",
			regexp: regexp.MustCompile(`[tT][wW][iI][tT][tT][eE][rR].*[1-9][0-9]+-[0-9a-zA-Z]{40}`),
		},
		{
			name:   "Twitter OAuth",
			regexp: regexp.MustCompile(`[tT][wW][iI][tT][tT][eE][rR].*[''|"][0-9a-zA-Z]{35,44}[''|"]`),
		},

		{
			name:   "GitHub personal access token",
			regexp: regexp.MustCompile(`ghp_[a-zA-Z0-9]{36}`),
		},
		{
			name:   "GitHub fine-grained access token",
			regexp: regexp.MustCompile(`github_pat_[a-zA-Z0-9]{22}_[a-zA-Z0-9]{59}`),
		},
		{
			name:   "GitHub action temporary token",
			regexp: regexp.MustCompile(`ghs_[a-zA-Z0-9]{36}`),
		},
	}
})

type credentials struct {
	issue.MetaData
	memo             *core.Memo
	pattern          *regexp.Regexp
	entropyThreshold float64
	perCharThreshold float64
	truncate         int
	ignoreEntropy    bool
	minEntropyLength int
}

func truncate(s string, n int) string {
	if n > len(s) {
		return s
	}
	return s[:n]
}

func (r *credentials) isHighEntropyString(str string) bool {
	if len(str) < r.minEntropyLength {
		return false
	}
	s := truncate(str, r.truncate)
	key := entropyCacheKey(s)
	if val, ok := r.memo.Get(key); ok {
		return val.(bool)
	}

	entropy := zxcvbn.PasswordStrength(s, nil).Entropy
	entropyPerChar := entropy / float64(len(s))
	res := (entropy >= r.entropyThreshold ||
		(entropy >= (r.entropyThreshold/2) &&
			entropyPerChar >= r.perCharThreshold))
	r.memo.Add(key, res)
	return res
}

type secretResult struct {
	ok          bool
	patternName string
}

func (r *credentials) isSecretPattern(str string) (bool, string) {
	if len(str) < r.minEntropyLength {
		return false, ""
	}
	key := secretPatternCacheKey(str)
	if res, ok := r.memo.Get(key); ok {
		secretRes := res.(secretResult)
		return secretRes.ok, secretRes.patternName
	}
	for _, pattern := range secretsPatterns() {
		if pattern.regexp.MatchString(str) {
			r.memo.Add(key, secretResult{true, pattern.name})
			return true, pattern.name
		}
	}
	r.memo.Add(key, secretResult{false, ""})
	return false, ""
}

func (r *credentials) Match(n ast.Node, ctx *core.Context) (*issue.Issue, error) {
	r.memo = ctx.Memo
	switch node := n.(type) {
	case *ast.AssignStmt:
		return r.matchAssign(node, ctx)
	case *ast.ValueSpec:
		return r.matchValueSpec(node, ctx)
	case *ast.BinaryExpr:
		return r.matchEqualityCheck(node, ctx)
	case *ast.CompositeLit:
		return r.matchCompositeLit(node, ctx)
	}
	return nil, core.ErrNoIssue
}

func (r *credentials) matchAssign(assign *ast.AssignStmt, ctx *core.Context) (*issue.Issue, error) {
	for _, i := range assign.Lhs {
		if ident, ok := i.(*ast.Ident); ok {

			if r.pattern.MatchString(ident.Name) {
				for _, e := range assign.Rhs {
					if val, err := core.GetString(e); err == nil {
						if r.ignoreEntropy || (!r.ignoreEntropy && r.isHighEntropyString(val)) {
							return ctx.NewIssue(assign, r.ID(), r.What, r.Severity, r.Confidence), nil
						}
					}
				}
			}

			for _, e := range assign.Rhs {
				val, err := core.GetString(e)
				if err != nil {
					continue
				}

				if r.ignoreEntropy || r.isHighEntropyString(val) {
					if ok, patternName := r.isSecretPattern(val); ok {
						return ctx.NewIssue(assign, r.ID(), fmt.Sprintf("%s: %s", r.What, patternName), r.Severity, r.Confidence), nil
					}
				}
			}
		}
	}
	return nil, core.ErrNoIssue
}

func (r *credentials) matchValueSpec(valueSpec *ast.ValueSpec, ctx *core.Context) (*issue.Issue, error) {

	for index, ident := range valueSpec.Names {
		if r.pattern.MatchString(ident.Name) && valueSpec.Values != nil {

			if len(valueSpec.Values) <= index {
				index = len(valueSpec.Values) - 1
			}
			if val, err := core.GetString(valueSpec.Values[index]); err == nil {
				if r.ignoreEntropy || (!r.ignoreEntropy && r.isHighEntropyString(val)) {
					return ctx.NewIssue(valueSpec, r.ID(), r.What, r.Severity, r.Confidence), nil
				}
			}
		}
	}

	for _, ident := range valueSpec.Values {
		if val, err := core.GetString(ident); err == nil {
			if r.ignoreEntropy || r.isHighEntropyString(val) {
				if ok, patternName := r.isSecretPattern(val); ok {
					return ctx.NewIssue(valueSpec, r.ID(), fmt.Sprintf("%s: %s", r.What, patternName), r.Severity, r.Confidence), nil
				}
			}
		}
	}

	return nil, core.ErrNoIssue
}

func (r *credentials) matchEqualityCheck(binaryExpr *ast.BinaryExpr, ctx *core.Context) (*issue.Issue, error) {
	if binaryExpr.Op == token.EQL || binaryExpr.Op == token.NEQ {
		ident, ok := binaryExpr.X.(*ast.Ident)
		if !ok {
			ident, _ = binaryExpr.Y.(*ast.Ident)
		}

		if ident != nil && r.pattern.MatchString(ident.Name) {
			valueNode := binaryExpr.Y
			if !ok {
				valueNode = binaryExpr.X
			}
			if val, err := core.GetString(valueNode); err == nil {
				if r.ignoreEntropy || (!r.ignoreEntropy && r.isHighEntropyString(val)) {
					return ctx.NewIssue(binaryExpr, r.ID(), r.What, r.Severity, r.Confidence), nil
				}
			}
		}

		identStrConst, ok := binaryExpr.X.(*ast.BasicLit)
		if !ok {
			identStrConst, ok = binaryExpr.Y.(*ast.BasicLit)
		}

		if ok && identStrConst.Kind == token.STRING {
			s, err := core.GetString(identStrConst)
			if err != nil {
				return nil, core.ErrNoIssue
			}
			if r.ignoreEntropy || r.isHighEntropyString(s) {
				if ok, patternName := r.isSecretPattern(s); ok {
					return ctx.NewIssue(binaryExpr, r.ID(), fmt.Sprintf("%s: %s", r.What, patternName), r.Severity, r.Confidence), nil
				}
			}
		}
	}
	return nil, core.ErrNoIssue
}

func (r *credentials) matchCompositeLit(lit *ast.CompositeLit, ctx *core.Context) (*issue.Issue, error) {
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {

			matchedKey := false
			if ident, ok := kv.Key.(*ast.Ident); ok {
				if r.pattern.MatchString(ident.Name) {
					matchedKey = true
				}
			}
			if keyStr, err := core.GetString(kv.Key); err == nil {
				if r.pattern.MatchString(keyStr) {
					matchedKey = true
				}
			}

			if matchedKey {
				if val, err := core.GetString(kv.Value); err == nil {
					if r.ignoreEntropy || r.isHighEntropyString(val) {
						return ctx.NewIssue(lit, r.ID(), r.What, r.Severity, r.Confidence), nil
					}
				}
			}

			if val, err := core.GetString(kv.Value); err == nil {
				if r.ignoreEntropy || r.isHighEntropyString(val) {
					if ok, patternName := r.isSecretPattern(val); ok {
						return ctx.NewIssue(lit, r.ID(), fmt.Sprintf("%s: %s", r.What, patternName), r.Severity, r.Confidence), nil
					}
				}
			}
		}
	}
	return nil, core.ErrNoIssue
}

func newHardcodedCredentials(id string, conf core.Config) (core.Rule, []ast.Node) {
	pattern := `(?i)passwd|pass|password|pwd|secret|token|pw|apiKey|bearer|cred`
	entropyThreshold := 80.0
	perCharThreshold := 3.0
	ignoreEntropy := false
	truncateString := 16
	minEntropyLength := 8
	if val, ok := conf[id]; ok {
		conf := val.(map[string]interface{})
		if configPattern, ok := conf["pattern"]; ok {
			if cfgPattern, ok := configPattern.(string); ok {
				pattern = cfgPattern
			}
		}

		if configIgnoreEntropy, ok := conf["ignore_entropy"]; ok {
			if cfgIgnoreEntropy, ok := configIgnoreEntropy.(bool); ok {
				ignoreEntropy = cfgIgnoreEntropy
			}
		}
		if configEntropyThreshold, ok := conf["entropy_threshold"]; ok {
			if cfgEntropyThreshold, ok := configEntropyThreshold.(string); ok {
				if parsedNum, err := strconv.ParseFloat(cfgEntropyThreshold, 64); err == nil {
					entropyThreshold = parsedNum
				}
			}
		}
		if configCharThreshold, ok := conf["per_char_threshold"]; ok {
			if cfgCharThreshold, ok := configCharThreshold.(string); ok {
				if parsedNum, err := strconv.ParseFloat(cfgCharThreshold, 64); err == nil {
					perCharThreshold = parsedNum
				}
			}
		}
		if configTruncate, ok := conf["truncate"]; ok {
			if cfgTruncate, ok := configTruncate.(string); ok {
				if parsedInt, err := strconv.Atoi(cfgTruncate); err == nil {
					truncateString = parsedInt
				}
			}
		}
		if configMinEntropyLength, ok := conf["min_entropy_length"]; ok {
			if cfgMinEntropyLength, ok := configMinEntropyLength.(string); ok {
				if parsedInt, err := strconv.Atoi(cfgMinEntropyLength); err == nil {
					minEntropyLength = parsedInt
				}
			}
		}
	}

	return &credentials{
		pattern:          core.MustCompile(pattern),
		entropyThreshold: entropyThreshold,
		perCharThreshold: perCharThreshold,
		ignoreEntropy:    ignoreEntropy,
		truncate:         truncateString,
		minEntropyLength: minEntropyLength,
		MetaData:         issue.NewMetaData(id, "Potential hardcoded credentials", issue.High, issue.Low),
	}, []ast.Node{(*ast.AssignStmt)(nil), (*ast.ValueSpec)(nil), (*ast.BinaryExpr)(nil), (*ast.CompositeLit)(nil)}
}
