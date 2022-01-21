
module Retag
  class Repo

    include Utils
    attr_reader :repo, :branch, :revision, :name

    def initialize(repo, branch)
      @repo = repo
      @branch = branch
      @gitlab = Gitlab.client
    end

    def tag!(tag, message: nil)
      begin
        result = @gitlab.tag(name, tag)
        if result.to_h.dig('commit', 'short_id').to_s == revision
          # Success: tag with same revision already exists
          return true
        end
      rescue Gitlab::Error::NotFound
        # Success: there is no such tag
      end
      
      @gitlab.create_tag(name, tag, revision, message)
    end

    def name
      @name ||= @repo.split(':').last.gsub('.git', '')
    end

    def revision
      @revision ||= begin
        rev, _name = cmd!("git ls-remote #{repo} #{branch}", capture: true).split("\n").select{|line| line["heads/#{branch}"] }.first.split
        rev[0..7]
      end
    end

  end
end




# ==> /var/log/gitlab/gitlab-rails/api_json.log <==
# {"time":"2022-01-21T10:48:07.308Z","severity":"INFO",
# "duration_s":0.20214,"db_duration_s":0.00607,"view_duration_s":0.19607,"status":201,
# "method":"POST","path":"/api/v4/projects/aggredator%2Fservices%2Fuprid3/repository/tags",
# "params":[{"key":"tag_name","value":"testtag3"},{"key":"ref","value":"master"}],
# "host":"br.rnds.pro","remote_ip":"213.138.65.74, 172.22.20.31, 213.138.65.74","ua":"curl/7.79.1",
# "route":"/api/:version/projects/:id/repository/tags","user_id":38,"username":"bot",
# "queue_duration_s":0.008366,"gitaly_calls":1,"gitaly_duration_s":0.16823,"redis_calls":6,
# "redis_duration_s":0.004274,"redis_read_bytes":113,"redis_write_bytes":521,"redis_cache_calls":6,
# "redis_cache_duration_s":0.004274,"redis_cache_read_bytes":113,"redis_cache_write_bytes":521,"db_count":10,
# "db_write_count":0,"db_cached_count":0,"cpu_s":0.034309,"mem_objects":15111,"mem_bytes":920832,"mem_mallocs":3159,
# "mem_total_bytes":1525272,"correlation_id":"01FSY40ANS3TD0CJJTDCQXGQ1N","meta.user":"bot","meta.project":"aggredator/services/uprid3",
# "meta.root_namespace":"aggredator","meta.caller_id":"POST /api/:version/projects/:id/repository/tags",
# "meta.remote_ip":"213.138.65.74","meta.feature_category":"source_code_management","meta.client_id":
# "user/38","content_length":"0"}

# ==> /var/log/gitlab/gitlab-rails/api_json.log <==
# {"time":"2022-01-21T10:49:36.954Z","severity":"INFO",
# "duration_s":0.01892,"db_duration_s":0.0036,"view_duration_s":0.01532,"status":400,
# "method":"POST","path":"/api/v4/projects/aggredator%2Fservices%2Fuprid3/repository/tags",
# "params":[{"key":"tag_name","value":"44444444"},{"key":"ref","value":"509a3719"},{"key":"message","value":{"message":"hello"}},{"key":"release_description","value":""}],"host":"br.rnds.pro","remote_ip":"213.138.65.74, 172.22.20.31, 213.138.65.74","ua":"Gitlab Ruby Gem 4.18.0","route":"/api/:version/projects/:id/repository/tags","user_id":38,"username":"bot","queue_duration_s":0.007279,"db_count":6,"db_write_count":0,"db_cached_count":0,"cpu_s":0.022143,"mem_objects":11483,"mem_bytes":783064,"mem_mallocs":2634,"mem_total_bytes":1242384,"correlation_id":"01FSY432CZMEFNDJQ88HMNW0E8","meta.user":"bot","meta.project":"aggredator/services/uprid3","meta.root_namespace":"aggredator","meta.caller_id":"POST /api/:version/projects/:id/repository/tags","meta.remote_ip":"213.138.65.74","meta.feature_category":"source_code_management","meta.client_id":"user/38","content_length":"78"}


