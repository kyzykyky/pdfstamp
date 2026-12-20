#!/usr/bin/env bash
# On the release runner only. Never overwrite files of a published version.
set -euo pipefail
tag=${GITHUB_REF_NAME:?Expected a version tag}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Expected vX.Y.Z'; exit 1; }
version=${tag#v}
files=(PDFStamp-Windows-x64.zip PDFStamp-Linux-x64.tar.gz
       PDFStamp-macOS-arm64.zip PDFStamp-macOS-amd64.zip)

cd packages
for file in "${files[@]}"; do test -s "$file"; done
unzip -tq PDFStamp-Windows-x64.zip
unzip -Z1 PDFStamp-Windows-x64.zip | grep -Fx 'PDFStamp.exe'
tar -tzf PDFStamp-Linux-x64.tar.gz | grep -Fx 'PDFStamp/PDFStamp'
for arch in arm64 amd64; do
  file="PDFStamp-macOS-$arch.zip"
  unzip -tq "$file"
  unzip -Z1 "$file" | grep -Fx 'PDF Stamp.app/Contents/MacOS/PDFStamp'
done
sha256sum "${files[@]}" > SHA256SUMS.txt

# Keep the release in draft until every download is present and verified.
# A re-run can complete a partial draft, or verify an existing public release.
notes="../packaging/releases/$version.md"
if ! draft=$(gh release view "$tag" --json isDraft --jq '.isDraft'); then
  options=(--generate-notes)
  if [[ -s "$notes" ]]; then options=(--notes-file "$notes"); fi
  gh release create "$tag" --draft --verify-tag --title "PDF Stamp $version" "${options[@]}"
  draft=true
fi

verify_assets() {
  local dest="$1"
  mkdir "$dest"
  gh release download "$tag" --dir "$dest"
  # ZIP and tar timestamps may differ on a rebuild. Verify immutable releases
  # against their own manifest, freshly uploaded releases against local files too.
  (cd "$dest" && sha256sum "${files[@]}" | cmp - SHA256SUMS.txt)
  if [[ "$draft" == true ]]; then
    cmp SHA256SUMS.txt "$dest/SHA256SUMS.txt"
  else
    cp "$dest/SHA256SUMS.txt" SHA256SUMS.txt
  fi
}

if [[ "$draft" == true ]]; then
  gh release upload "$tag" --clobber "${files[@]}" SHA256SUMS.txt
  verify_assets "$RUNNER_TEMP/draft"
  gh release edit "$tag" --draft=false
fi
test "$(gh release view "$tag" --json isDraft --jq '.isDraft')" = false
verify_assets "$RUNNER_TEMP/published"
gh release view "$tag" --json url --jq '.url' >> "$GITHUB_STEP_SUMMARY"
cat SHA256SUMS.txt >> "$GITHUB_STEP_SUMMARY"
