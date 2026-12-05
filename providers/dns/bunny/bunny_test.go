package bunny

import (
	"testing"

	"github.com/go-acme/lego/v5/internal/tester"
	"github.com/nrdcg/bunny-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const envDomain = envNamespace + "DOMAIN"

var envTest = tester.NewEnvTest(
	EnvAPIKey, EnvZoneID, EnvZonesMapping).
	WithDomain(envDomain)

func TestNewDNSProvider(t *testing.T) {
	testCases := []struct {
		desc     string
		envVars  map[string]string
		expected string
	}{
		{
			desc: "success",
			envVars: map[string]string{
				EnvAPIKey: "123",
			},
		},
		{
			desc: "missing credentials",
			envVars: map[string]string{
				EnvAPIKey: "",
			},
			expected: "bunny: some credentials information are missing: BUNNY_API_KEY",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			defer envTest.RestoreEnv()

			envTest.ClearEnv()

			envTest.Apply(test.envVars)

			p, err := NewDNSProvider()

			if test.expected == "" {
				require.NoError(t, err)
				require.NotNil(t, p)
				require.NotNil(t, p.config)
			} else {
				require.EqualError(t, err, test.expected)
			}
		})
	}
}

func TestNewDNSProviderConfig(t *testing.T) {
	testCases := []struct {
		desc     string
		apiKey   string
		ttl      int
		expected string
	}{
		{
			desc:   "success",
			ttl:    minTTL,
			apiKey: "123",
		},
		{
			desc:     "missing credentials",
			ttl:      minTTL,
			expected: "bunny: credentials missing",
		},
		{
			desc:   "invalid TTL",
			apiKey: "123",
			ttl:    10,
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			config := NewDefaultConfig()
			config.APIKey = test.apiKey
			config.TTL = test.ttl

			p, err := NewDNSProviderConfig(config)

			if test.expected == "" {
				require.NoError(t, err)
				require.NotNil(t, p)
				require.NotNil(t, p.config)
			} else {
				require.EqualError(t, err, test.expected)
			}
		})
	}
}

func TestLivePresent(t *testing.T) {
	if !envTest.IsLiveTest() {
		t.Skip("skipping live test")
	}

	envTest.RestoreEnv()

	provider, err := NewDNSProvider()
	require.NoError(t, err)

	err = provider.Present(t.Context(), envTest.GetDomain(), "", "123d==")
	require.NoError(t, err)
}

func TestLiveCleanUp(t *testing.T) {
	if !envTest.IsLiveTest() {
		t.Skip("skipping live test")
	}

	envTest.RestoreEnv()

	provider, err := NewDNSProvider()
	require.NoError(t, err)

	err = provider.CleanUp(t.Context(), envTest.GetDomain(), "", "123d==")
	require.NoError(t, err)
}

func Test_findZoneIDFromMapping(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc     string
		domain   string
		mapping  map[string]int64
		expected int64
		found    bool
	}{
		{
			desc:   "apex",
			domain: "_acme-challenge.example.com",
			mapping: map[string]int64{
				"example.com": 10,
			},
			expected: 10,
			found:    true,
		},
		{
			desc:   "longest subdomain",
			domain: "_acme-challenge.foo.bar.example.com",
			mapping: map[string]int64{
				"example.com":     1,
				"bar.example.com": 2,
			},
			expected: 2,
			found:    true,
		},
		{
			desc:   "not found",
			domain: "_acme-challenge.foo.example.com",
			mapping: map[string]int64{
				"example.org": 3,
			},
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			zoneID, found := findZoneIDFromMapping(test.mapping, test.domain)

			assert.Equal(t, test.found, found)
			assert.Equal(t, test.expected, zoneID)
		})
	}
}

func Test_zoneMatches(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		desc     string
		zone     *bunny.DNSZone
		authZone string
		expected bool
	}{
		{
			desc:     "apex match",
			zone:     &bunny.DNSZone{Domain: new("example.com")},
			authZone: "_acme-challenge.foo.example.com",
			expected: true,
		},
		{
			desc:     "delegated zone match",
			zone:     &bunny.DNSZone{Domain: new("bar.example.com")},
			authZone: "_acme-challenge.foo.bar.example.com",
			expected: true,
		},
		{
			desc:     "no match",
			zone:     &bunny.DNSZone{Domain: new("example.org")},
			authZone: "_acme-challenge.foo.example.com",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.expected, zoneMatches(test.zone, test.authZone))
		})
	}
}

func TestNewDNSProvider_zonesMapping(t *testing.T) {
	testCases := []struct {
		desc     string
		envVars  map[string]string
		expected map[string]int64
		err      string
	}{
		{
			desc: "valid mapping",
			envVars: map[string]string{
				EnvAPIKey:       "123",
				EnvZonesMapping: "example.com:42,bar.example.com:99",
			},
			expected: map[string]int64{
				"example.com":     42,
				"bar.example.com": 99,
			},
		},
		{
			desc: "invalid mapping",
			envVars: map[string]string{
				EnvAPIKey:       "123",
				EnvZonesMapping: "example.com",
			},
			err: "bunny: zones mapping: incorrect pair: example.com",
		},
		{
			desc: "invalid zone id",
			envVars: map[string]string{
				EnvAPIKey:       "123",
				EnvZonesMapping: "example.com:not-a-number",
			},
			err: `bunny: zones mapping: invalid zone ID for "example.com": strconv.ParseInt: parsing "not-a-number": invalid syntax`,
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			defer envTest.RestoreEnv()

			envTest.ClearEnv()
			envTest.Apply(test.envVars)

			p, err := NewDNSProvider()

			if test.err != "" {
				require.EqualError(t, err, test.err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, p)
			assert.Equal(t, test.expected, p.config.ZonesMapping)
		})
	}
}

func Test_findZone(t *testing.T) {
	testCases := []struct {
		desc     string
		domain   string
		items    []*bunny.DNSZone
		expected *bunny.DNSZone
	}{
		{
			desc:   "found subdomain",
			domain: "_acme-challenge.foo.bar.example.com",
			items: []*bunny.DNSZone{
				{ID: new(int64(1)), Domain: new("example.com")},
				{ID: new(int64(2)), Domain: new("example.org")},
				{ID: new(int64(4)), Domain: new("bar.example.org")},
				{ID: new(int64(5)), Domain: new("bar.example.com")},
				{ID: new(int64(6)), Domain: new("foo.example.com")},
			},
			expected: &bunny.DNSZone{
				ID:     new(int64(5)),
				Domain: new("bar.example.com"),
			},
		},
		{
			desc:   "found the longest subdomain",
			domain: "_acme-challenge.foo.bar.example.com",
			items: []*bunny.DNSZone{
				{ID: new(int64(7)), Domain: new("foo.bar.example.com")},
				{ID: new(int64(1)), Domain: new("example.com")},
				{ID: new(int64(2)), Domain: new("example.org")},
				{ID: new(int64(4)), Domain: new("bar.example.org")},
				{ID: new(int64(5)), Domain: new("bar.example.com")},
				{ID: new(int64(6)), Domain: new("foo.example.com")},
			},
			expected: &bunny.DNSZone{
				ID:     new(int64(7)),
				Domain: new("foo.bar.example.com"),
			},
		},
		{
			desc:   "found apex",
			domain: "_acme-challenge.foo.bar.example.com",
			items: []*bunny.DNSZone{
				{ID: new(int64(1)), Domain: new("example.com")},
				{ID: new(int64(2)), Domain: new("example.org")},
				{ID: new(int64(4)), Domain: new("bar.example.org")},
				{ID: new(int64(6)), Domain: new("foo.example.com")},
			},
			expected: &bunny.DNSZone{
				ID:     new(int64(1)),
				Domain: new("example.com"),
			},
		},
		{
			desc:   "not found",
			domain: "_acme-challenge.foo.bar.example.com",
			items: []*bunny.DNSZone{
				{ID: new(int64(2)), Domain: new("example.org")},
				{ID: new(int64(4)), Domain: new("bar.example.org")},
				{ID: new(int64(6)), Domain: new("foo.example.com")},
			},
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			zones := &bunny.DNSZones{Items: test.items}

			zone := findZone(zones, test.domain)

			assert.Equal(t, test.expected, zone)
		})
	}
}

func Test_possibleDomains(t *testing.T) {
	testCases := []struct {
		desc     string
		domain   string
		expected []string
	}{
		{
			desc:     "apex",
			domain:   "example.com",
			expected: []string{"example.com"},
		},
		{
			desc:     "CCTLD",
			domain:   "example.co.uk",
			expected: []string{"example.co.uk"},
		},
		{
			desc:     "long domain",
			domain:   "_acme-challenge.foo.bar.example.com",
			expected: []string{"_acme-challenge.foo.bar.example.com", "foo.bar.example.com", "bar.example.com", "example.com"},
		},
		{
			desc:   "empty",
			domain: "",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			domains := possibleDomains(test.domain)

			assert.Equal(t, test.expected, domains)
		})
	}
}
