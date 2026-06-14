package bored

import (
	"context"
	"regexp"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes bored as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/bored-cli/bored"
//
// The init below registers it; the host then dereferences bored:// URIs by
// routing to the operations Register installs. The same Domain also builds the
// standalone bored binary (see cli.NewApp), so the binary and a host share one
// source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the bored driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "bored",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "bored",
			Short:  "A command line for the Bored API.",
			Long: `A command line for the Bored API.

bored reads public activity data from bored-api.appbrewery.com over plain HTTPS,
shapes it into clean records, and prints output that pipes into the rest of your
tools. No API key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/bored-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// Resolver op: one random activity, home of `bored random`.
	kit.Handle(app, kit.OpMeta{Name: "random", Group: "read", Single: true,
		Summary: "Get a random activity suggestion", URIType: "key",
		Resolver: true}, getRandom)

	// List op: filter activities by type, participants, or price.
	kit.Handle(app, kit.OpMeta{Name: "filter", Group: "read", List: true,
		Summary: "Filter activities by type, participants, or price",
		URIType: "key"}, filterActivities)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type randomInput struct {
	Client *Client `kit:"inject"`
}

type filterInput struct {
	Type         string  `kit:"flag" help:"activity type (education,recreational,social,diy,charity,cooking,relaxation,music,busywork)"`
	Participants int     `kit:"flag" help:"number of participants"`
	MinPrice     float64 `kit:"flag" help:"minimum price (0=free, 1=max)"`
	MaxPrice     float64 `kit:"flag" help:"maximum price"`
	Client       *Client `kit:"inject"`
}

// --- handlers ---

func getRandom(ctx context.Context, in randomInput, emit func(*Activity) error) error {
	a, err := in.Client.Random(ctx)
	if err != nil {
		return err
	}
	return emit(a)
}

func filterActivities(ctx context.Context, in filterInput, emit func(*Activity) error) error {
	activities, err := in.Client.Filter(ctx, in.Type, in.Participants, in.MinPrice, in.MaxPrice)
	if err != nil {
		return err
	}
	for i := range activities {
		if err := emit(&activities[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: the URI-native string functions, pure and network-free ---

var (
	keyRE  = regexp.MustCompile(`^\d{6,7}$`)
	typeRE = regexp.MustCompile(`^(education|recreational|social|diy|charity|cooking|relaxation|music|busywork)$`)
)

// Classify turns any accepted input into the canonical (type, id), so
// `ant resolve` and `ant url` touch no network.
//
//   - Alphanumeric key (6-7 digits): ("key", input)
//   - Type word (one of the 9 valid types): ("type", input)
//   - Otherwise: ("query", input)
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("bored reference must not be empty")
	}
	switch {
	case keyRE.MatchString(input):
		return "key", input, nil
	case typeRE.MatchString(input):
		return "type", input, nil
	default:
		return "query", input, nil
	}
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "key":
		return BaseURL + "/filter?key=" + id, nil
	case "type":
		return BaseURL + "/filter?type=" + id, nil
	case "query":
		return BaseURL + "/random", nil
	default:
		return "", errs.Usage("bored has no resource type %q", uriType)
	}
}

// mapErr converts a library error into the kit error kind that carries the
// right exit code. Add sentinel mappings here as the library grows.
func mapErr(err error) error {
	return err
}
