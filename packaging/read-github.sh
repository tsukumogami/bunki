# shellcheck shell=bash
# Sourced, never run: reads GitHub's API with a few tries, so one failed
# answer isn't taken for a fault in what is being checked.
#
#   read_github <file> <gh api argument>...
#
# writes the answer to <file> and returns
#
#   0  GitHub answered
#   3  GitHub answered that there's no such thing (404), which no second try
#      changes
#   1  no try got an answer, or none that the caller's --jq filter took: a
#      filter that calls error() has the read tried again
#
# Between tries it waits READ_GITHUB_WAITS seconds, one number per wait, so
# there is one try more than there are numbers. A try is stopped after
# READ_GITHUB_LIMIT seconds, since gh sets no limit of its own. With the
# defaults a read ends within three minutes. Only the tests set the two, so
# they needn't wait that long.
#
# It is for reads only. A write whose answer was lost may have been made, and a
# second try would make it twice.

read_github() {
  local out=$1 err="$1.err" waits pid watch code
  shift
  read -r -a waits <<< "${READ_GITHUB_WAITS-5 15 30}"
  while :; do
    code=0
    gh api "$@" > "$out" 2> "$err" &
    pid=$!
    # With its output closed, a sleep that outlives the read holds up nothing.
    (sleep "${READ_GITHUB_LIMIT:-30}" && kill "$pid") > /dev/null 2>&1 &
    watch=$!
    wait "$pid" 2> /dev/null || code=$?
    kill "$watch" 2> /dev/null || true
    wait "$watch" 2> /dev/null || true
    [ "$code" -ne 0 ] || return 0
    if grep -Fq "(HTTP 404)" "$err"; then
      return 3
    fi
    echo "GitHub couldn't be read (exit $code): $(head -n 1 "$err")" >&2
    [ "${#waits[@]}" -gt 0 ] || return 1
    echo "Trying again in ${waits[0]} s" >&2
    sleep "${waits[0]}"
    waits=(${waits[@]+"${waits[@]:1}"})
  done
}
