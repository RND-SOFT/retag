require 'tempfile'
require 'json'

module Retag
  class Image

    include Utils
    attr_reader :full, :image, :tag, :api, :repo, :uri

    def initialize(image, tag, suffix: nil, api: nil)
      @image = image
      @tag = tag
      @tag = "#{@tag}-#{suffix}" if suffix.present?
      @full = "#{@image}:#{@tag}"
      @api = api

      @uri = ::URI.parse("https://#{@image}").normalize
      @repo = @uri.path
      @repo[0..0] = ''
      @uri.path = ''
    end

    MANIFEST_CONTENT_TYPE = 'application/vnd.docker.distribution.manifest.v2+json'

    def retag!(newtag = tag, newproject: nil)
      project, *_rest = repo.split('/')
      registry = repo
      newrepo = "#{newproject}/#{registry}"

      Tempfile.create('manifest') do |file|
        manifest = get_manifest
        file.write(manifest.to_json)
        file.flush

        if newtag.to_s.strip != tag.to_s.strip
          result = cmd!("curl -s -u '#{dockerauth(uri.host)}' -H 'Content-Type: #{MANIFEST_CONTENT_TYPE}' -H 'Accept: #{MANIFEST_CONTENT_TYPE}' -X PUT --data-binary @#{file.path} '#{uri}/v2/#{repo}/manifests/#{newtag}' -o -", capture: true).strip
          raise result unless result.empty?
        end

        if newproject && project != newproject
          unless api == 'harbor'
            raise "Unable to promote image #{repo} -> #{newrepo} with #{api.inspect} api: Unimplemented"
          end

          newregistry = registry.split('/').join('-')
          newrepo = "#{newproject}/#{newregistry}"
          
          result = cmd!(
            "curl -s -u '#{dockerauth(uri.host)}' -X POST '#{uri}/api/v2.0/projects/#{newproject}/repositories/#{newregistry}/artifacts?from=#{repo}:#{newtag}' -o -", capture: true
          ).strip
        end

        raise result unless result.empty?
      end

      newuri = uri.dup
      newuri.path = "/#{newrepo}".gsub('//', '/')
      Image.new(newuri.hostname + newuri.path, newtag)
    end

    def get_manifest
      manifest = JSON.parse(cmd!("curl -s -u '#{dockerauth(uri.host)}' -H 'Accept: #{MANIFEST_CONTENT_TYPE}' '#{uri}/v2/#{repo}/manifests/#{tag}' -o -", capture: true).strip)
      unless manifest.dig('layers') || manifest.dig('config') || manifest.dig('manifests')
        raise manifest.inspect
      end

      manifest
    end

  end
end

