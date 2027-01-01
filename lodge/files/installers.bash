# `brew install` and `mise use -g` stop for a tool that Lodge installs
# another way, and say what to run. Everything else goes on as before, and
# `command brew` and `command mise` always do.
__lodge_with_brew=' @BREW@ '
__lodge_with_mise=' @MISE@ '
__lodge_mise_setup=' @SETUP@ '

# __lodge_keep keeps what a name was before these lines: the program, or a
# function such as the one that `mise activate` sets up.
__lodge_keep() {
  local def
  def=$(declare -f "$1" 2>/dev/null)
  case "$def" in
    *"__lodge_$1 "*) ;;
    '') eval "__lodge_$1() { command $1 \"\$@\"; }" ;;
    *) eval "__lodge_$1${def#"$1"}" ;;
  esac
}
__lodge_keep brew
__lodge_keep mise
unset -f __lodge_keep

# __lodge_stop says what to run: the tool, its version if one was given,
# whether the tool is in the setup already, the installer that was asked,
# then the command as it was typed.
__lodge_stop() {
  local tool=$1 version=$2 kept=$3 asked=$4 with=mise other=Homebrew
  shift 4
  if [ "$asked" = mise ]; then
    with=Homebrew other=mise
  fi
  {
    if [ "$kept" = 1 ]; then
      printf 'lodge: %s is in your setup, and Lodge writes the version that mise installs. To change it:\n' "$tool"
      printf '  lodge install %s --version %s\n' "$tool" "${version:-<version>}"
    else
      printf 'lodge: Lodge installs %s with %s, so that one installer holds each tool. To install it:\n' "$tool" "$with"
      printf '  lodge install %s%s\n' "$tool" "${version:+ --version $version}"
    fi
    printf 'To go on with %s:\n  command' "$other"
    printf ' %q' "$@"
    printf '\n'
  } >&2
  return 1
}

brew() {
  local arg name version
  if [ "${1-}" = install ]; then
    for arg in "${@:2}"; do
      case "$arg" in
        --cask | --casks)
          __lodge_brew "$@"
          return
          ;;
      esac
    done
    for arg in "${@:2}"; do
      name=${arg#homebrew/core/}
      case "$__lodge_with_brew" in
        # A formula with a version in its name that the setup holds.
        *" $name "*) continue ;;
      esac
      version=
      case "$name" in
        *@*) version=${name#*@} name=${name%%@*} ;;
      esac
      case "$__lodge_with_mise" in
        *" $name "*)
          __lodge_stop "$name" "$version" 0 brew brew "$@"
          return
          ;;
      esac
    done
  fi
  __lodge_brew "$@"
}

mise() {
  local arg name version target='' override=0 here=1 skip=0
  case "${1-}" in
    use | u)
      # Of --global, --path and --env, mise follows the last one.
      for arg in "${@:2}"; do
        case "$arg" in
          --global) target=global ;;
          --override) override=1 ;;
          -p | --path | --path=* | -e | --env | --env=*) target=file ;;
          -C | --cd | --cd=*) here=0 ;;
          --*) ;;
          -*)
            # -g, also with other short flags in one word, such as -gy.
            case "${arg//[fnqvy]/}" in
              -g) target=global ;;
            esac
            ;;
        esac
      done
      if [ -z "$target" ] && [ "$here" = 1 ] && [ "$PWD" = "$HOME" ]; then
        # In the home directory, mise writes to its global config.
        target=global
      fi
      if [ "$target" = global ] || [ "$override" = 1 ]; then
        for arg in "${@:2}"; do
          if [ "$skip" = 1 ]; then
            skip=0
            continue
          fi
          case "$arg" in
            -e | --env | -E | -j | --jobs | -p | --path | -C | --cd | --postinstall | --tool-option | --minimum-release-age | --remove)
              skip=1
              continue
              ;;
          esac
          name=${arg%%\[*}
          version=
          case "$name" in
            *@*) version=${name#*@} name=${name%%@*} ;;
          esac
          case "$__lodge_with_brew" in
            *" $name "*)
              __lodge_stop "$name" "" 0 mise mise "$@"
              return
              ;;
          esac
          case "$__lodge_mise_setup" in
            *" $name "*)
              __lodge_stop "$name" "$version" 1 mise mise "$@"
              return
              ;;
          esac
        done
      fi
      ;;
  esac
  __lodge_mise "$@"
}
