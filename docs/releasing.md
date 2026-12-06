# Releasing Spectra Player

1. Merge the changes you want to ship. For a build without publishing, run
   **Actions → Release builds → Run workflow** and download the three artifacts.
2. Tag the exact commit you want to release and push just that tag. Both
   `1.0.1` and `v1.0.1` formats work. For example:

   ```bash
   git switch main
   git pull --ff-only
   git tag -a 1.0.1 -m "Spectra Player 1.0.1"
   git push origin refs/tags/1.0.1
   ```

3. Follow the workflow in Actions. It creates a GitHub Release only when all
   three test and build jobs succeeded. Do not create the release separately
   in the GitHub UI; the workflow creates it, and does not replace existing
   releases. Add or edit release notes after the upload if desired.

Release downloads are Windows x64, Linux x64 and Linux ARM64 ZIPs, plus
`SHA256SUMS.txt`. The ZIPs include license notices, but not music, effect packs,
or duplicate copies of the source. GitHub provides source archives for the tag.

The Linux jobs use the same Debian 11/glibc 2.31 baseline on native x64 and
ARM64 runners to avoid picking up the newer Ubuntu runner ABI. Build dependencies
come from the signed Debian archive because Bullseye is end-of-life. This targets
Steam Linux Runtime 3 (Sniper) compatibility; it does not substitute for
testing on Steam Frame hardware.
