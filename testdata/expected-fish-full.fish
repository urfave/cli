# greet fish shell completion

function __fish_greet_no_subcommand --description 'Test if there has been any subcommand yet'
    not __fish_greet_seen_subcommand_from config c info i in some-command hidden-command usage u
end

function __fish_greet_seen_subcommand_from --description 'Test if one of the subcommands has been given'
    set -l words (commandline -opc)
    set -l is_value
    for word in $words[2..-1]
        if set -q is_value[1]
            set is_value
        else if contains -- $word -socket --socket -flag --flag -fl --fl -f --f -logfile --logfile -foofile --foofile -sub-flag --sub-flag -sub-fl --sub-fl
            set is_value true
        else if contains -- $word $argv
            return 0
        end
    end
    return 1
end

complete -c greet -n '__fish_greet_no_subcommand' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_no_subcommand' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_no_subcommand' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_no_subcommand' -l logfile -r
complete -c greet -n '__fish_greet_no_subcommand' -l foofile -r
complete -x -c greet -n '__fish_greet_no_subcommand' -a 'config' -d 'another usage test'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -l foofile -r
complete -x -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -a 'sub-config' -d 'another usage test'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -f -l sub-flag -l sub-fl -s s -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -f -l sub-command-flag -d 'some usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -x -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and not __fish_greet_seen_subcommand_from help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -l socket -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -f -l sub-flag -l sub-fl -s s -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss; and __fish_greet_seen_subcommand_from help h' -f -l sub-command-flag -d 'some usage text'
complete -x -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -x -c greet -n '__fish_greet_no_subcommand' -a 'info' -d 'retrieve generic information'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -x -c greet -n '__fish_greet_seen_subcommand_from info i in; and not __fish_greet_seen_subcommand_from help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and __fish_greet_seen_subcommand_from help h' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from info i in; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -x -c greet -n '__fish_greet_no_subcommand' -a 'some-command'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -x -c greet -n '__fish_greet_seen_subcommand_from some-command; and not __fish_greet_seen_subcommand_from help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and __fish_greet_seen_subcommand_from help h' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from some-command; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -f -l completable
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -x -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and not __fish_greet_seen_subcommand_from help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and __fish_greet_seen_subcommand_from help h' -f -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from hidden-command; and __fish_greet_seen_subcommand_from help h' -f -l completable
complete -x -c greet -n '__fish_greet_no_subcommand' -a 'usage' -d 'standard usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -l foofile -r
complete -x -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -a 'sub-usage' -d 'standard usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -f -l sub-command-flag -s s -d 'some usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -f -l help -s h -d 'show help'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -x -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and not __fish_greet_seen_subcommand_from help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and __fish_greet_seen_subcommand_from help h' -l socket -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and __fish_greet_seen_subcommand_from help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from sub-usage su; and __fish_greet_seen_subcommand_from help h' -f -l sub-command-flag -s s -d 'some usage text'
complete -x -c greet -n '__fish_greet_seen_subcommand_from usage u; and not __fish_greet_seen_subcommand_from sub-usage su help h' -a 'help' -d 'Shows a list of commands or help for one command'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from help h' -l socket -s s -r -d 'some \'usage\' text'
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from help h' -l logfile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from help h' -l foofile -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from help h' -l flag -l fl -s f -r
complete -c greet -n '__fish_greet_seen_subcommand_from usage u; and __fish_greet_seen_subcommand_from help h' -f -l another-flag -s b -d 'another usage text'
