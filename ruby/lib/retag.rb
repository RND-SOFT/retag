# frozen_string_literal: true

require 'logger'
require 'active_support/all'
require 'gitlab'
require_relative 'retag/version'
require_relative 'retag/logger'
require_relative 'retag/utils'
require_relative 'retag/image'
require_relative 'retag/repo'
require_relative 'retag/service'

module Retag
  class Error < StandardError; end
end

