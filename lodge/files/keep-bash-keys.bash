# These lines are present only with Keep Bash keys, and claim slots once.
if [[ ! ${__lodge_keys_loaded-} ]] && (( BASH_VERSINFO[0] > 5 || BASH_VERSINFO[0] == 5 && BASH_VERSINFO[1] >= 2 )); then
  __lodge_keys_loaded=1

  __lodge_keys_bind() {
    local map=$1 key=$2 widget=$3 bindings row
    bindings=$(
      \builtin bind -m "$map" -p &&
      \builtin bind -m "$map" -s &&
      \builtin bind -m "$map" -X
    ) || return 0
    while IFS= read -r row; do
      case $row in
        '"\C-x": self-insert'|'"\C-x\000": self-insert')
          [[ $map == vi-insert ]] || return 0 ;;
        '"\C-x"'*|'"\C-x\000"'*|'"\C-x'"$key"*) return 0 ;;
      esac
    done <<< "$bindings"
    \builtin bind -m "$map" -x '"\C-x'"$key"'": '"$widget"
  }

  # The vendor initializer, including its unconditional key writes, runs
  # only in the child. Only the resulting edit comes back to Readline.
  __lodge_fzf_widget() {
    local result
    result=$(
      local init
      init=$(\command fzf --bash) || return
      \builtin unset -f -- "$1"
      \builtin eval "$init" >/dev/null || return
      \builtin declare -F -- "$1" >/dev/null || return
      "$1" || return
      \builtin printf 'READLINE_LINE=%q READLINE_POINT=%q' "$READLINE_LINE" "$READLINE_POINT"
    ) || return 0
    \builtin eval "$result"
  }

  __lodge_fzf_history() { __lodge_fzf_widget __fzf_history__; }
  __lodge_fzf_files() { __lodge_fzf_widget fzf-file-widget; }

  __lodge_atuin_history() {
    local mode=emacs __atuin_macro_chain_keymap=
    if \builtin declare -F __atuin_history >/dev/null; then
      if [[ $(\builtin bind -v) == *'set editing-mode vi'* ]]; then
        mode=vim-insert
      fi
      __atuin_history --keymap-mode="$mode"
    elif @FZF@ && \command -v fzf >/dev/null; then
      __lodge_fzf_history
    fi
  }

  __lodge_keys_finish() {
    local status=$? i map history= files= init
    if [[ ${__lodge_keys_finished-} ]]; then return "$status"; fi
    __lodge_keys_finished=1
    for i in "${!PROMPT_COMMAND[@]}"; do
      if [[ ${PROMPT_COMMAND[i]} == "$__lodge_keys_prompt" ]]; then
        \builtin unset 'PROMPT_COMMAND[i]' 2>/dev/null || :
      fi
    done

    # Let personal lines (including Snow's loader) initialize Atuin first.
    if @ATUIN@ && \command -v atuin >/dev/null; then
      if [[ ${__atuin_initialized-} != true ]]; then
        if init=$(ATUIN_NOBIND=true \command atuin init bash); then
          \builtin eval "$init"
          # bash-preexec appends its installer to PROMPT_COMMAND. Bash
          # won't run the new entry until the next prompt. Run it at
          # prompt scope now so Atuin records even the first command.
          if [[ -t 0 ]] && \builtin declare -F __bp_install >/dev/null; then
            for i in "${PROMPT_COMMAND[@]}"; do
              if [[ $i == '__bp_install "$_"' ]]; then
                __lodge_keys_install_preexec=1
                break
              fi
            done
          fi
        fi
      fi
      if [[ -z ${ATUIN_NOBIND-} ]] && \builtin declare -F __atuin_history >/dev/null; then
        history=__lodge_atuin_history
      fi
    fi
    if @FZF@ && \command -v fzf >/dev/null; then
      files=__lodge_fzf_files
      history=${history:-__lodge_fzf_history}
    fi
    for map in emacs-standard vi-insert; do
      if [[ $history ]]; then __lodge_keys_bind "$map" h "$history"; fi
      if [[ $files ]]; then __lodge_keys_bind "$map" f "$files"; fi
    done
    \builtin unset __lodge_keys_prompt
    \builtin unset -f __lodge_keys_bind
    return "$status"
  }

  # Wait until .bashrc has finished before the first bind: later lines may
  # set vi mode or bind their own keys. Keep slot 0 for scalar assignments
  # to PROMPT_COMMAND; replacing the array or unsetting it drops the hook.
  __lodge_keys_pc_attrs=$(\builtin declare -p PROMPT_COMMAND 2>/dev/null) || :
  __lodge_keys_pc_attrs=${__lodge_keys_pc_attrs#declare -}
  case ${__lodge_keys_pc_attrs%% *} in
    *[Arn]*) ;; # Not a writable scalar or indexed array.
    *)
      __lodge_keys_prompt='__lodge_keys_finish; if [[ ${__lodge_keys_install_preexec-} ]]; then \builtin unset __lodge_keys_install_preexec; __bp_install "$_" || :; fi'
      PROMPT_COMMAND[0]=${PROMPT_COMMAND[0]-}
      PROMPT_COMMAND+=("$__lodge_keys_prompt") ;;
  esac
  \builtin unset __lodge_keys_pc_attrs
fi
