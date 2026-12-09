# Changelog

## v1.1.0 — 2026-12-09

### Changed
- The default API origin is now `https://api.routme.io`. The previous default, `https://app.getvive.ai`, no longer resolves, so clients that relied on it could not reach the API. A custom base URL and its environment variable work as before.
- README and package metadata now link to RoutMe (https://routme.io, https://docs.routme.io).
- The `User-Agent` header reports `vive-go/1.1`.

## v1.0.0

- Initial release.
