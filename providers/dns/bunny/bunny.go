// Package bunny implements a DNS provider for solving the DNS-01 challenge using Bunny DNS.
package bunny

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-acme/lego/v5/challenge"
	"github.com/go-acme/lego/v5/challenge/dns01"
	"github.com/go-acme/lego/v5/internal/ptr"
	"github.com/go-acme/lego/v5/internal/useragent"
	"github.com/go-acme/lego/v5/log"
	"github.com/go-acme/lego/v5/platform/env"
	"github.com/go-acme/lego/v5/providers/dns/internal/clientdebug"
	"github.com/nrdcg/bunny-go"
	"golang.org/x/net/publicsuffix"
)

// Environment variables names.
const (
	envNamespace = "BUNNY_"

	EnvAPIKey = envNamespace + "API_KEY"

	EnvZoneID       = envNamespace + "ZONE_ID"
	EnvZonesMapping = envNamespace + "ZONES_MAPPING"

	EnvTTL                = envNamespace + "TTL"
	EnvPropagationTimeout = envNamespace + "PROPAGATION_TIMEOUT"
	EnvPollingInterval    = envNamespace + "POLLING_INTERVAL"
	EnvHTTPTimeout        = envNamespace + "HTTP_TIMEOUT"
)

const minTTL = 60

var _ challenge.ProviderTimeout = (*DNSProvider)(nil)

// Config is used to configure the creation of the DNSProvider.
type Config struct {
	APIKey string

	ZoneID       int64
	ZonesMapping map[string]int64

	PropagationTimeout time.Duration
	PollingInterval    time.Duration
	TTL                int
	HTTPClient         *http.Client
}

// NewDefaultConfig returns a default configuration for the DNSProvider.
func NewDefaultConfig() *Config {
	config := &Config{
		TTL:                env.GetOrDefaultInt(EnvTTL, minTTL),
		PropagationTimeout: env.GetOrDefaultSecond(EnvPropagationTimeout, 120*time.Second),
		PollingInterval:    env.GetOrDefaultSecond(EnvPollingInterval, dns01.DefaultPollingInterval),
		HTTPClient: &http.Client{
			Timeout: env.GetOrDefaultSecond(EnvHTTPTimeout, 30*time.Second),
		},
	}

	if zoneIDRaw := env.GetOrFile(EnvZoneID); zoneIDRaw != "" {
		if zoneID, err := strconv.ParseInt(zoneIDRaw, 10, 64); err == nil {
			config.ZoneID = zoneID
		}
	}

	return config
}

// DNSProvider implements the challenge.Provider interface.
type DNSProvider struct {
	config *Config
	client *bunny.Client
}

// NewDNSProvider returns a DNSProvider instance configured for bunny.
// Credentials must be passed in the environment variable: BUNNY_API_KEY.
//
// If BUNNY_ZONE_ID or BUNNY_ZONES_MAPPING is set, zone discovery skips listing all DNS zones.
// This is required for scoped API keys that only grant access to specific zones.
func NewDNSProvider() (*DNSProvider, error) {
	values, err := env.Get(EnvAPIKey)
	if err != nil {
		return nil, fmt.Errorf("bunny: %w", err)
	}

	config := NewDefaultConfig()
	config.APIKey = values[EnvAPIKey]

	mapping := env.GetOrDefaultString(EnvZonesMapping, "")
	if mapping != "" {
		pairs, err := env.ParsePairs(mapping)
		if err != nil {
			return nil, fmt.Errorf("bunny: zones mapping: %w", err)
		}

		config.ZonesMapping = make(map[string]int64, len(pairs))

		for domain, idRaw := range pairs {
			id, err := strconv.ParseInt(idRaw, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("bunny: zones mapping: invalid zone ID for %q: %w", domain, err)
			}

			config.ZonesMapping[domain] = id
		}
	}

	return NewDNSProviderConfig(config)
}

// NewDNSProviderConfig return a DNSProvider instance configured for bunny.
func NewDNSProviderConfig(config *Config) (*DNSProvider, error) {
	if config == nil {
		return nil, errors.New("bunny: the configuration of the DNS provider is nil")
	}

	if config.APIKey == "" {
		return nil, errors.New("bunny: credentials missing")
	}

	if config.TTL < minTTL {
		log.Warnf(log.LazySprintf("bunny: invalid TTL, TTL (%d) must be greater than %d", config.TTL, minTTL))

		config.TTL = minTTL
	}

	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}

	config.HTTPClient = clientdebug.Wrap(config.HTTPClient)

	return &DNSProvider{
		config: config,
		client: bunny.NewClient(config.APIKey,
			bunny.WithUserAgent(useragent.Get()),
			bunny.WithHTTPClient(config.HTTPClient),
		),
	}, nil
}

// Timeout returns the timeout and interval to use when checking for DNS propagation.
// Adjusting here to cope with spikes in propagation times.
func (d *DNSProvider) Timeout() (timeout, interval time.Duration) {
	return d.config.PropagationTimeout, d.config.PollingInterval
}

// Present creates a TXT record to fulfill the dns-01 challenge.
func (d *DNSProvider) Present(ctx context.Context, domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(ctx, domain, keyAuth)

	zone, err := d.findZone(ctx, dns01.UnFqdn(info.EffectiveFQDN))
	if err != nil {
		return fmt.Errorf("bunny: %w", err)
	}

	subDomain, err := dns01.ExtractSubDomain(info.EffectiveFQDN, ptr.Deref(zone.Domain))
	if err != nil {
		return fmt.Errorf("bunny: %w", err)
	}

	record := &bunny.AddOrUpdateDNSRecordOptions{
		Type:  new(bunny.DNSRecordTypeTXT),
		Name:  new(subDomain),
		Value: new(info.Value),
		TTL:   new(int32(d.config.TTL)),
	}

	if _, err := d.client.DNSZone.AddDNSRecord(ctx, ptr.Deref(zone.ID), record); err != nil {
		return fmt.Errorf("bunny: failed to add TXT record: fqdn=%s, zoneID=%d: %w", info.EffectiveFQDN, ptr.Deref(zone.ID), err)
	}

	return nil
}

// CleanUp removes the TXT record matching the specified parameters.
func (d *DNSProvider) CleanUp(ctx context.Context, domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(ctx, domain, keyAuth)

	zone, err := d.findZone(ctx, dns01.UnFqdn(info.EffectiveFQDN))
	if err != nil {
		return fmt.Errorf("bunny: %w", err)
	}

	subDomain, err := dns01.ExtractSubDomain(info.EffectiveFQDN, ptr.Deref(zone.Domain))
	if err != nil {
		return fmt.Errorf("bunny: %w", err)
	}

	var record *bunny.DNSRecord

	for _, r := range zone.Records {
		if ptr.Deref(r.Name) == subDomain && ptr.Deref(r.Type) == bunny.DNSRecordTypeTXT && ptr.Deref(r.Value) == info.Value {
			r := r
			record = &r

			break
		}
	}

	if record == nil {
		return fmt.Errorf("bunny: could not find TXT record zone=%d, subdomain=%s", ptr.Deref(zone.ID), subDomain)
	}

	if err := d.client.DNSZone.DeleteDNSRecord(ctx, ptr.Deref(zone.ID), ptr.Deref(record.ID)); err != nil {
		return fmt.Errorf("bunny: failed to delete TXT record: id=%d, name=%s: %w", ptr.Deref(record.ID), ptr.Deref(record.Name), err)
	}

	return nil
}

func (d *DNSProvider) findZone(ctx context.Context, authZone string) (*bunny.DNSZone, error) {
	switch {
	case len(d.config.ZonesMapping) > 0:
		zoneID, ok := findZoneIDFromMapping(d.config.ZonesMapping, authZone)
		if !ok {
			return nil, fmt.Errorf("could not find DNSZone domain=%s", authZone)
		}

		return d.client.DNSZone.Get(ctx, zoneID)

	case d.config.ZoneID != 0:
		zone, err := d.client.DNSZone.Get(ctx, d.config.ZoneID)
		if err != nil {
			return nil, err
		}

		if !zoneMatches(zone, authZone) {
			return nil, fmt.Errorf("could not find DNSZone domain=%s", authZone)
		}

		return zone, nil

	default:
		zones, err := d.client.DNSZone.List(ctx, nil)
		if err != nil {
			return nil, err
		}

		zone := findZone(zones, authZone)
		if zone == nil {
			return nil, fmt.Errorf("could not find DNSZone domain=%s", authZone)
		}

		return zone, nil
	}
}

func zoneMatches(zone *bunny.DNSZone, authZone string) bool {
	if zone == nil || zone.Domain == nil {
		return false
	}

	return slices.Contains(possibleDomains(authZone), ptr.Deref(zone.Domain))
}

func findZoneIDFromMapping(mapping map[string]int64, domain string) (int64, bool) {
	var (
		zoneID       int64
		domainLength int
		found        bool
	)

	for _, d := range possibleDomains(domain) {
		id, ok := mapping[d]
		if ok && domainLength < len(d) {
			domainLength = len(d)
			zoneID = id
			found = true
		}
	}

	return zoneID, found
}

func findZone(zones *bunny.DNSZones, domain string) *bunny.DNSZone {
	domains := possibleDomains(domain)

	var domainLength int

	var zone *bunny.DNSZone

	for _, item := range zones.Items {
		if item == nil {
			continue
		}

		curr := ptr.Deref(item.Domain)

		if slices.Contains(domains, curr) && domainLength < len(curr) {
			domainLength = len(curr)

			zone = item
		}
	}

	return zone
}

func possibleDomains(domain string) []string {
	var domains []string

	tld, _ := publicsuffix.PublicSuffix(domain)
	for d := range dns01.DomainsSeq(domain) {
		if tld == d {
			// skip the TLD
			break
		}

		domains = append(domains, dns01.UnFqdn(d))
	}

	return domains
}
