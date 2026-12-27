# Workspace: switch to one, then create one
# starts at: Workspace [
wait view Home
key w
wait view green
sleep 1500ms
key down
sleep 600ms
key s
sleep 2s
key n
sleep 600ms
type canary
sleep 500ms
key enter
wait view Home
sleep 300ms
key w
wait view canary
sleep 3s
