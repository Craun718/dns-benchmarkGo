import csv
import threading
from urllib.parse import urlparse
import requests
from concurrent.futures import ThreadPoolExecutor, as_completed

import tldextract
from bs4 import BeautifulSoup
from tqdm import tqdm

import os


def filte_urls(urls):
    filtered_urls = set()
    for url in urls:
        parsed_url = urlparse(url)
        if not parsed_url.scheme:
            url = f"https://{url}"

        # 第二步：解析域名，拆分子域名、根域名、顶级域名
        extracted = tldextract.extract(url)
        # 根域名 = 域名主体 + 顶级域名（如google + com = google.com）
        url = f"https://{extracted.domain}.{extracted.suffix}"

        filtered_urls.add(url)

    return list(filtered_urls)


def get_website_title(url):

    # 配置请求头，模拟浏览器访问（避免被反爬）
    http_headers = {
        "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
    }

    try:
        # 发送GET请求，设置超时时间
        response = requests.get(url, headers=http_headers, timeout=10)
        response.raise_for_status()  # 抛出HTTP错误（如404、500）
        response.encoding = response.apparent_encoding  # 自动识别编码（解决乱码）

        # 解析HTML
        soup = BeautifulSoup(response.text, "html.parser")
        title_tag = soup.find("title")

        if title_tag:
            return title_tag.get_text(strip=True)  # 去除首尾空格
        else:
            return "未找到<title>标签"

    except requests.exceptions.HTTPError as e:
        return f"HTTP错误: {e}"
    except requests.exceptions.ConnectionError:
        return "连接错误: 无法访问该网站"
    except requests.exceptions.Timeout:
        return "超时错误: 请求超过时间限制"
    except Exception as e:
        return f"未知错误: {str(e)}"


def batch_get_titles(urls, max_workers=10):
    """
    批量获取网站标题，限制最大并发线程数

    参数:
        urls: 要获取标题的URL列表
        max_workers: 最大并发线程数，默认为10

    返回:
        包含URL和对应标题的字典
    """
    results = {}
    lock = threading.Lock()

    def worker(url):
        title = get_website_title(url)
        with lock:
            results[url] = title
        return url, title

    # 使用线程池控制并发数
    with ThreadPoolExecutor(max_workers=max_workers) as executor:
        # 提交所有任务
        future_to_url = {executor.submit(worker, url): url for url in urls}

        # 等待所有任务完成
        for future in tqdm(
            as_completed(future_to_url), total=len(urls), desc="获取网站标题中"
        ):
            url = future_to_url[future]
            try:
                # 获取结果（已经在worker函数中处理了存储）
                _, _ = future.result()
            except Exception as exc:
                print(f"URL {url} 生成异常: {exc}")
                with lock:
                    results[url] = f"处理错误: {exc}"

    return results


os.chdir(os.path.dirname(__file__))
with open("./domains.txt", "r", encoding="utf-8") as f:
    lines = f.readlines()


headers = ["domain", "description"]
with open("./domains.csv", "w", encoding="utf-8", newline="") as f:
    writer = csv.writer(f)
    writer.writerow(headers)
    for line in lines:
        line = line.strip()
        if line.endswith("."):
            line = line[:-1]
        writer.writerow([line, ""])

with open("./domains.csv", "r", encoding="utf-8") as f:
    reader = csv.DictReader(f)
    rows = list(reader)


urls = [row["domain"] for row in rows]
urls = filte_urls(urls)
titles_dict = batch_get_titles(urls, max_workers=20)

with open("./domains_with_titles.csv", "w", encoding="utf-8", newline="") as f:
    writer = csv.writer(f)
    writer.writerow(headers)
    for url in urls:
        domain = url
        title = titles_dict.get(domain, "")
        if any(code in title for code in ["500", "501", "502", "503"]):
            continue
        writer.writerow([domain, title])
