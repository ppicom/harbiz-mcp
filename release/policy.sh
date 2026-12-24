release_due() {
  [[ $1 -gt 0 ]] && [[ ${GITHUB_EVENT_NAME:-} != schedule || -n $2 ]]
}

approve_candidate() {
  local tag=$1 sha=$2
  [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 1
  [[ -z $(git tag --list "$tag") ]] || return 1
  case ${MODE:-preview} in
    preview) return 0 ;;
    publish) [[ $tag == "${EXPECTED_TAG:-}" && $sha == "${EXPECTED_SHA:-}" ]] ;;
    *) return 1 ;;
  esac
}
