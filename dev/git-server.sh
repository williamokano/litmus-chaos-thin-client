#!/bin/sh
# A git server for the GitOps tests: http://git/cgi-bin/git/repo.git, with the user
# "litmus" (the name Litmus sends along with a token) and the password "secret".
set -e
apk add -q --no-cache git git-daemon busybox-extras

git init -q --bare -b main /srv/repo.git
git -C /srv/repo.git config http.receivepack true
blob=$(echo "GitOps tests" | git -C /srv/repo.git hash-object -w --stdin)
tree=$(printf '100644 blob %s\tREADME\n' "$blob" | git -C /srv/repo.git mktree)
commit=$(git -C /srv/repo.git -c user.name=dev -c user.email=dev@example.com commit-tree -m init "$tree")
git -C /srv/repo.git update-ref refs/heads/main "$commit"
git -C /srv/repo.git update-ref refs/heads/other "$commit"

mkdir -p /www/cgi-bin
printf '#!/bin/sh\nGIT_PROJECT_ROOT=/srv GIT_HTTP_EXPORT_ALL=1 exec git http-backend\n' >/www/cgi-bin/git
chmod +x /www/cgi-bin/git
echo '/cgi-bin:litmus:secret' >/etc/httpd.conf
exec busybox-extras httpd -f -p 80 -h /www -c /etc/httpd.conf
