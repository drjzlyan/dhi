# The office: people at work, a request answered, a walk to a desk — rendered by scripts/record.sh ({{OUT}}, {{WORK}} are filled in).
Output "{{OUT}}/office.gif"
Output "{{OUT}}/office.mp4"
Output "{{WORK}}/office.txt"

Set Shell bash
Set FontSize 15
Set Width 1440
Set Height 860
Set Padding 16
Set Framerate 20
Set TypingSpeed 80ms
Set WindowBar Colorful
Set BorderRadius 10
Set Theme { "name": "dhi-dusk", "background": "#0D0E16", "foreground": "#ECEAF4", "cursor": "#FF9F43", "selection": "#232842", "black": "#0D0E16", "red": "#FF7B7B", "green": "#7EE081", "yellow": "#F5D547", "blue": "#A3A4FF", "magenta": "#E879F9", "cyan": "#2DD4BF", "white": "#ECEAF4", "brightBlack": "#8D92AB", "brightRed": "#FF7B7B", "brightGreen": "#7EE081", "brightYellow": "#F5D547", "brightBlue": "#A3A4FF", "brightMagenta": "#E879F9", "brightCyan": "#2DD4BF", "brightWhite": "#FFFFFF" }

Hide
Type ". '{{WORK}}/env-demo.sh' && cd '{{WORK}}/acme' && clear && dhi"
Enter
Sleep 4s

# Give three people work in #general, then walk into the office.
# DHI opens in the office; the channels are three sections on.
Type "]]]"
Sleep 500ms
Type "i"
Type@15ms "@forge add a rate limit to the users API"
Enter
Sleep 700ms
Type@15ms "@quill write the docs page for it"
Enter
Sleep 700ms
Type@15ms "@sage write tests for it"
Enter
Sleep 500ms
Escape
Sleep 600ms
# 1 leads back to the office.
Type "1"
Sleep 1s
Show
Sleep 2s
Right
# Quill walks over with a question; yes sends them back to work.
Sleep 9s
Type "y"
Sleep 5s
# Walk up to someone: their chat opens.
Enter
Sleep 4s
