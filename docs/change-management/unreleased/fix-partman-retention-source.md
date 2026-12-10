### Fixed
- Partition cleanup can re-read a parent's retention before each candidate drop. Unavailable or invalid policy keeps the partition (CARD-M1-12 follow-up, PR #72 finding 2).
