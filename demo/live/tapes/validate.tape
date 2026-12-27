# Validate: two errors, each with its file and line
# starts at: Validate
# args: --chdir environments/staging
wait view Home
key v
wait view undeclared resource
sleep 2s
key down
sleep 1500ms
key enter
sleep 3s
