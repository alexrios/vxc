#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
git ls-files -s -z | perl -e '
undef $/;
my (%mode, @files);
for my $rec (split /\0/, <STDIN>) {
  next unless $rec =~ /^(\d+) \S+ \d\t(.*)$/s;
  $mode{$2} = $1;
  push @files, $2;
}
@files = @ARGV if @ARGV;
my %exe = map { $_ => 1 } qw(7f454c46 cffaedfe cefaedfe feedface feedfacf cafebabe);
my $bad = 0;
for my $f (@files) {
  my $mode = $mode{$f} // "";
  if ($mode eq "120000") { print STDERR "committed symlink: $f\n"; $bad = 1; next }
  next unless -f $f;
  my $head = "";
  if (open my $h, "<:raw", $f) { read $h, $head, 4; close $h }
  if ($mode eq "100755" and substr($head, 0, 2) ne "#!") { print STDERR "executable bit on a non-script: $f\n"; $bad = 1 }
  next if $f =~ m{(?:^|/)testdata/};
  if ($exe{unpack("H*", $head)}) { print STDERR "committed executable: $f\n"; $bad = 1; next }
  if ((-s $f) > 1048576 and system("grep", "-Iq", ".", "--", $f) != 0) { print STDERR "committed binary over 1 MB: $f\n"; $bad = 1 }
}
exit $bad;
' -- "$@"
