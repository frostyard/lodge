# These lines are present only with Keep Bash keys, and claim slots once.
if [[ ! ${__lodge_keys_loaded-} ]] && (( BASH_VERSINFO[0] > 5 || BASH_VERSINFO[0] == 5 && BASH_VERSINFO[1] >= 2 )); then
  __lodge_keys_loaded=1

  __lodge_keys_free() {
    local map=$1 key=$2 bindings row seq
    bindings=$(
      \builtin bind -m "$map" -p &&
      \builtin bind -m "$map" -s &&
      \builtin bind -m "$map" -X
    ) || return 1
    while IFS= read -r row; do
      [[ $row == '"\C-x'* ]] || continue
      if [[ $map == vi-insert && ( $row == '"\C-x": self-insert' || $row == '"\C-x\000": self-insert' ) ]]; then
        continue
      fi
      seq=${row#\"}
      seq=${seq%%\"*}
      seq=${seq%\\000}
      # Don't replace a key, one of its prefixes, or a longer chord.
      if [[ $seq == "$key"* || $key == "$seq"* ]]; then return 1; fi
    done <<< "$bindings"
    return 0
  }

  __lodge_keys_eval_init() {
    local __lodge_expand_aliases= __lodge_init_status=0
    if \builtin shopt -q expand_aliases; then
      __lodge_expand_aliases=1
      \builtin shopt -u expand_aliases
    fi
    \builtin eval "$1" || __lodge_init_status=$?
    if [[ $__lodge_expand_aliases ]]; then \builtin shopt -s expand_aliases; fi
    return "$__lodge_init_status"
  }

  # The vendor initializer, including its unconditional key writes, runs
  # only in the child. Return the edit and any deletions to the real shell.
  __lodge_fzf_widget() {
    local result offset
    local -a __lodge_fzf_deleted=()
    result=$(
      local init
      init=$(\command fzf --bash) || return
      \builtin unset -f -- "$1"
      __lodge_keys_eval_init "$init" >/dev/null || return
      \builtin declare -F -- "$1" >/dev/null || return
      __fzf_history_delete() {
        local n
        while IFS= read -r n; do
          if [[ $n =~ ^[1-9][0-9]*$ ]]; then
            __lodge_fzf_deleted+=("$n")
          fi
        done < <(\command sort -rnu -- "$1")
      }
      "$1" >/dev/null || : # Esc can leave deletions without an edit.
      if (( ${#__lodge_fzf_deleted[@]} )); then
        \builtin printf '__lodge_fzf_deleted+=(%s)\n' "${__lodge_fzf_deleted[@]}"
      fi
      \builtin printf 'READLINE_LINE=%q READLINE_POINT=%q' "$READLINE_LINE" "$READLINE_POINT"
    ) || return 0
    \builtin eval "$result"
    for offset in "${__lodge_fzf_deleted[@]}"; do
      \builtin history -d "$offset"
    done
    if (( ${#__lodge_fzf_deleted[@]} )) && \builtin shopt -q histappend; then
      \builtin history -w
    fi
  }

  __lodge_fzf_history() { __lodge_fzf_widget __fzf_history__; }
  __lodge_fzf_files() { __lodge_fzf_widget fzf-file-widget; }

  __lodge_atuin_history() {
    # As in atuin-bind, the second half of the macro can become accept-line.
    # Keep our dispatch keys local to this map so Atuin's own helper setup
    # can't install a Ctrl+X prefix in a map where the person owns Ctrl+X.
    local __atuin_macro_chain_keymap=$1 __atuin_macro_chain='\C-x\C-_Lh0'
    \builtin bind -m "$1" '"\C-x\C-_Lh0": ""'
    __atuin_history --keymap-mode="$2"
  }

  __lodge_keys_bind_history() {
    local map=$1 mode=emacs
    __lodge_keys_free "$map" '\C-xh' || return 0
    if [[ $2 == atuin ]] && __lodge_keys_free "$map" '\C-x\C-_Lh1' && __lodge_keys_free "$map" '\C-x\C-_Lh0'; then
      if [[ $map == vi-insert ]]; then mode=vim-insert; fi
      \builtin bind -m "$map" -x '"\C-x\C-_Lh1": __lodge_atuin_history '"$map $mode"
      \builtin bind -m "$map" '"\C-x\C-_Lh0": ""'
      \builtin bind -m "$map" '"\C-xh": "\C-x\C-_Lh1\C-x\C-_Lh0"'
    elif [[ $3 ]]; then
      \builtin bind -m "$map" -x '"\C-xh": __lodge_fzf_history'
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
          __lodge_keys_eval_init "$init"
          # bash-preexec appends its installer to PROMPT_COMMAND. Bash
          # won't run the new entry until the next prompt. Run it now
          # at prompt scope instead of waiting for the next prompt.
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
      if [[ -z ${ATUIN_NOBIND-} && ${__atuin_macro_accept_line-} == accept-line ]] &&
         \builtin declare -F __atuin_history >/dev/null; then
        history=atuin
      fi
    fi
    if @FZF@ && \command -v fzf >/dev/null; then
      files=__lodge_fzf_files
    fi
    for map in emacs-standard vi-insert; do
      if [[ $history || $files ]]; then __lodge_keys_bind_history "$map" "$history" "$files"; fi
      if [[ $files ]] && __lodge_keys_free "$map" '\C-xf'; then
        \builtin bind -m "$map" -x '"\C-xf": __lodge_fzf_files'
      fi
    done
    \builtin unset __lodge_keys_prompt
    \builtin unset -f __lodge_keys_free __lodge_keys_bind_history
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
