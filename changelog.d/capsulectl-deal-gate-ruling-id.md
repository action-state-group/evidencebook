<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed: the share gate does not read a receipt's ruling id as text (#663)

- The ruling id a receipt shows (the first 12 hex characters of the ruling's digest) is taken out of a shared copy before the share gate checks it, as the deal's own id is. It is random hex, so one that happened to hold a short private number of the deal (an order `ORDER-1001` and a ruling id `ab1001cdef12`) refused the copy, about once in 38,000 shares for each such number. The same number anywhere else on the page still refuses the copy.
