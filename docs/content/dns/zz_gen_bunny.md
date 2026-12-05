---
title: "Bunny"
date: 2019-03-03T16:39:46+01:00
draft: false
slug: bunny
dnsprovider:
  since:    "v4.11.0"
  code:     "bunny"
  url:      "https://bunny.net"
---

<!-- THIS DOCUMENTATION IS AUTO-GENERATED. PLEASE DO NOT EDIT. -->
<!-- providers/dns/bunny/bunny.toml -->
<!-- THIS DOCUMENTATION IS AUTO-GENERATED. PLEASE DO NOT EDIT. -->


Configuration for [Bunny](https://bunny.net).


<!--more-->

- Code: `bunny`
- Since: v4.11.0


Here is an example bash command using the Bunny provider:

```bash
BUNNY_API_KEY=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxxxxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx \
lego run --dns bunny -d '*.example.com' -d example.com
```




## Credentials

| Environment Variable Name | Description |
|-----------------------|-------------|
| `BUNNY_API_KEY` | API key |

The environment variable names can be suffixed by `_FILE` to reference a file instead of a value.
More information [here]({{% ref "dns#configuration-and-credentials" %}}).


## Additional Configuration

| Environment Variable Name | Description |
|--------------------------------|-------------|
| `Additional` | {{% notice note %}}
Bunny [scoped AccessKeys](https://docs.bunny.net/docs/access-keys) that omit permission to list all DNS zones cannot use zone discovery via `GET /dnszone`.
Set `BUNNY_ZONE_ID` for a single zone, or `BUNNY_ZONES_MAPPING` when issuing certificates for multiple zones.
{{% /notice %}}
 |
| `BUNNY_HTTP_TIMEOUT` | API request timeout in seconds (Default: 30) |
| `BUNNY_POLLING_INTERVAL` | Time between DNS propagation check in seconds (Default: 2) |
| `BUNNY_PROPAGATION_TIMEOUT` | Maximum waiting time for DNS propagation in seconds (Default: 120) |
| `BUNNY_TTL` | The TTL of the TXT record used for the DNS challenge in seconds (Default: 60) |
| `BUNNY_ZONES_MAPPING` | Mapping of zone names to numeric zone IDs (e.g. 'example.com:12345,foo.example.com:67890'). Skips listing all zones. |
| `BUNNY_ZONE_ID` | Numeric DNS zone ID. Skips listing all zones; use with scoped API keys limited to one zone. |

The environment variable names can be suffixed by `_FILE` to reference a file instead of a value.
More information [here]({{% ref "dns#configuration-and-credentials" %}}).




## More information

- [API documentation](https://docs.bunny.net/reference/dnszonepublic_index)

<!-- THIS DOCUMENTATION IS AUTO-GENERATED. PLEASE DO NOT EDIT. -->
<!-- providers/dns/bunny/bunny.toml -->
<!-- THIS DOCUMENTATION IS AUTO-GENERATED. PLEASE DO NOT EDIT. -->
