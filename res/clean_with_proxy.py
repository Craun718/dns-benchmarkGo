# Copyright (C) 2025 ntskwk
#
# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU Affero General Public License as
# published by the Free Software Foundation, either version 3 of the
# License, or (at your option) any later version.
#
# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU Affero General Public License for more details.
#
# You should have received a copy of the GNU Affero General Public License
# along with this program.  If not, see <https://www.gnu.org/licenses/>.

import csv
from migrate_domains import filte_urls, batch_get_titles

with open("./domains_with_titles.csv", "r", encoding="utf-8", newline="") as f:
    reader = csv.DictReader(f)
    rows = list(reader)

fileted_rows = list()
urls = []
for row in rows:
    if all(
        code not in row["description"]
        for code in ["HTTP错误", "连接错误", "超时错误", "未知错误"]
    ):
        fileted_rows.append(row)
        continue

    urls.append(row["domain"])

urls = filte_urls(urls)
titles_dict = batch_get_titles(urls, max_workers=20)

with open(
    "./domains_with_titles_after_cleaning.csv", "w", encoding="utf-8", newline=""
) as f:
    writer = csv.writer(f)
    headers = ["domain", "description"]
    writer.writerow(headers)
    for row in rows:
        domain = row["domain"]
        title = titles_dict.get(domain, "")
        if any(
            code in title
            for code in [
                "500",
                "501",
                "502",
                "503",
                "400",
                "403",
                "404",
                "408",
                "429",
                "HTTP错误",
                "连接错误",
                "超时错误",
                "未知错误",
            ]
        ):
            continue
        writer.writerow([domain, title])
